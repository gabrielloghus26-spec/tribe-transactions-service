// Command api runs the transactions HTTP API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"transactions-routine/internal/account"
	"transactions-routine/internal/config"
	"transactions-routine/internal/httpapi"
	"transactions-routine/internal/postgres"
	"transactions-routine/internal/transaction"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger, os.Getenv); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, getenv func(string) string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop() // so a second Ctrl-C kills it right away
		logger.Info("shutting down: draining in-flight requests")
	}()

	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}

	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.HTTPAddr, err)
	}
	logger.Info("api listening", "addr", ln.Addr().String())
	return serve(ctx, ln, newHandler(logger, pool), cfg.ShutdownTimeout)
}

// serve runs until ctx is cancelled, then gives in-flight requests up to
// shutdownTimeout to finish.
func serve(ctx context.Context, ln net.Listener, handler http.Handler, shutdownTimeout time.Duration) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// Took too long. Kill whatever's left, otherwise pool.Close() in run
		// can hang waiting on those requests.
		_ = srv.Close()
		return fmt.Errorf("shutdown http server: %w", err)
	}
	return nil
}

func newHandler(logger *slog.Logger, pool *pgxpool.Pool) http.Handler {
	accounts := account.NewService(postgres.NewAccountRepository(pool))
	transactions := transaction.NewService(postgres.NewTransactionRepository(pool), time.Now)
	return httpapi.NewHandler(logger, accounts, transactions, pool)
}
