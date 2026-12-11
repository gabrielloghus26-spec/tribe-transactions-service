package transaction

// OperationType is the kind of transaction.
//
// The numbers are exposed in the API and seeded in the operation_types table,
// so never renumber them. New types go at the end, plus a migration.
type OperationType int

// Operation types. Keep in sync with the operation_types seed data.
const (
	NormalPurchase           OperationType = 1
	PurchaseWithInstallments OperationType = 2
	Withdrawal               OperationType = 3
	CreditVoucher            OperationType = 4
)

// OperationTypes is every known type. The integration test checks it against
// the DB seed.
var OperationTypes = []OperationType{NormalPurchase, PurchaseWithInstallments, Withdrawal, CreditVoucher}

// Valid reports whether t is a known type.
func (t OperationType) Valid() bool {
	return t.String() != ""
}

// IsDebit is true for anything that takes money out (purchases, withdrawals).
// Those get stored as negative amounts.
func (t OperationType) IsDebit() bool {
	switch t {
	case NormalPurchase, PurchaseWithInstallments, Withdrawal:
		return true
	default:
		return false
	}
}

// String returns the description, matching the DB. Empty for unknown types,
// which Valid relies on.
func (t OperationType) String() string {
	switch t {
	case NormalPurchase:
		return "Normal Purchase"
	case PurchaseWithInstallments:
		return "Purchase with installments"
	case Withdrawal:
		return "Withdrawal"
	case CreditVoucher:
		return "Credit Voucher"
	default:
		return ""
	}
}
