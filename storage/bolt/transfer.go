package bolt

import (
	"errors"

	"github.com/asdine/storm/v3"

	"github.com/filebrowser/filebrowser/v2/transfer"
)

type transferBackend struct {
	db *storm.DB
}

func (s transferBackend) FindByRecipient(id uint, limit int) ([]*transfer.Transfer, error) {
	v := []*transfer.Transfer{}
	err := s.db.Find("ToID", id, &v, storm.Limit(limit), storm.Reverse())
	if errors.Is(err, storm.ErrNotFound) {
		return []*transfer.Transfer{}, nil
	}

	return v, err
}

func (s transferBackend) Save(t *transfer.Transfer) error {
	return s.db.Save(t)
}

func (s transferBackend) MarkRead(recipient uint, ids []uint) error {
	for _, id := range ids {
		var t transfer.Transfer
		err := s.db.One("ID", id, &t)
		if errors.Is(err, storm.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if t.ToID != recipient || t.Read {
			continue
		}
		if err := s.db.UpdateField(&t, "Read", true); err != nil {
			return err
		}
	}

	return nil
}
