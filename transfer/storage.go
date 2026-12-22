package transfer

// StorageBackend is the interface to implement for a transfer storage.
type StorageBackend interface {
	// FindByRecipient returns the most recent transfers first.
	FindByRecipient(id uint, limit int) ([]*Transfer, error)
	Save(t *Transfer) error
	// MarkRead ignores the transfers that are not addressed to the recipient.
	MarkRead(recipient uint, ids []uint) error
}

// Storage is a transfer storage.
type Storage struct {
	StorageBackend
}

// NewStorage creates a transfer storage from a backend.
func NewStorage(back StorageBackend) *Storage {
	return &Storage{StorageBackend: back}
}
