-- +goose Up
CREATE TABLE accounts (
    account_id      BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_number TEXT NOT NULL,
    CONSTRAINT accounts_document_number_key UNIQUE (document_number)
);

CREATE TABLE operation_types (
    operation_type_id SMALLINT PRIMARY KEY,
    description       TEXT NOT NULL UNIQUE
);

INSERT INTO operation_types (operation_type_id, description) VALUES
    (1, 'Normal Purchase'),
    (2, 'Purchase with installments'),
    (3, 'Withdrawal'),
    (4, 'Credit Voucher');

CREATE TABLE transactions (
    transaction_id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id        BIGINT NOT NULL,
    operation_type_id SMALLINT NOT NULL,
    -- Signed: negative for purchases and withdrawals, positive for credits.
    amount            NUMERIC(19, 2) NOT NULL CHECK (amount <> 0),
    event_date        TIMESTAMPTZ NOT NULL,
    CONSTRAINT transactions_account_id_fkey
        FOREIGN KEY (account_id) REFERENCES accounts (account_id),
    CONSTRAINT transactions_operation_type_id_fkey
        FOREIGN KEY (operation_type_id) REFERENCES operation_types (operation_type_id)
);

-- Serves the foreign key and per-account, chronological reads.
CREATE INDEX transactions_account_id_event_date_idx ON transactions (account_id, event_date);

-- +goose Down
DROP TABLE transactions;
DROP TABLE operation_types;
DROP TABLE accounts;
