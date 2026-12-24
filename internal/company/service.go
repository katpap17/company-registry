package company

import (
	"context"
	"time"
	"uuid"
)

// Store saves companies. InTx runs the function in one transaction, so either
// everything in it is saved or nothing is.
type Store interface {
	InTx(ctx context.Context, fn func(Tx) error) error
	// GetCompany returns ErrNotFound if there is no such company.
	GetCompany(ctx context.Context, id uuid.UUID) (Company, error)
}

// Tx is what can be done inside a transaction.
type Tx interface {
	// NameExists ignores capital letters.
	NameExists(ctx context.Context, name string) (bool, error)
	// InsertCompany returns ErrNameTaken if another company has the name.
	InsertCompany(ctx context.Context, c Company) error
}

// Service has the operations on companies.
type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

// Create checks the input and saves a new company.
func (s *Service) Create(ctx context.Context, in CreateInput) (Company, error) {
	c, err := New(in, time.Now())
	if err != nil {
		return Company{}, err
	}

	err = s.store.InTx(ctx, func(tx Tx) error {
		exists, err := tx.NameExists(ctx, c.Name)
		if err != nil {
			return err
		}
		if exists {
			return ErrNameTaken
		}
		return tx.InsertCompany(ctx, c)
	})
	if err != nil {
		return Company{}, err
	}
	return c, nil
}

// Get returns the company with this ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Company, error) {
	return s.store.GetCompany(ctx, id)
}
