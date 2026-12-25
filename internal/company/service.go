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
	// NameExists ignores capital letters, and the company with exceptID.
	NameExists(ctx context.Context, name string, exceptID uuid.UUID) (bool, error)
	// InsertCompany returns ErrNameTaken if another company has the name.
	InsertCompany(ctx context.Context, c Company) error
	// GetCompanyForUpdate locks the company until the transaction ends. It
	// returns ErrNotFound if there is no such company.
	GetCompanyForUpdate(ctx context.Context, id uuid.UUID) (Company, error)
	// UpdateCompany returns ErrNameTaken if another company has the name.
	UpdateCompany(ctx context.Context, c Company) error
	// DeleteCompany returns ErrNotFound if there is no such company.
	DeleteCompany(ctx context.Context, id uuid.UUID) error
	InsertEvent(ctx context.Context, e Event) error
}

// Service has the operations on companies. Every change also saves an event, in
// the same transaction.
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
		exists, err := tx.NameExists(ctx, c.Name, c.ID)
		if err != nil {
			return err
		}
		if exists {
			return ErrNameTaken
		}
		if err := tx.InsertCompany(ctx, c); err != nil {
			return err
		}
		return tx.InsertEvent(ctx, newEvent(CompanyCreated, c.ID, c.CreatedAt, &c))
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

// Patch changes the fields that were sent and returns the updated company. If
// they all have the same value as before, nothing is saved.
func (s *Service) Patch(ctx context.Context, id uuid.UUID, in PatchInput) (Company, error) {
	if in == (PatchInput{}) {
		return Company{}, ErrEmptyPatch
	}

	var updated Company
	err := s.store.InTx(ctx, func(tx Tx) error {
		// The lock stops another patch from changing the company meanwhile.
		current, err := tx.GetCompanyForUpdate(ctx, id)
		if err != nil {
			return err
		}
		var changed bool
		updated, changed, err = current.Apply(in, time.Now())
		if err != nil || !changed {
			return err
		}

		if updated.Name != current.Name {
			exists, err := tx.NameExists(ctx, updated.Name, id)
			if err != nil {
				return err
			}
			if exists {
				return ErrNameTaken
			}
		}
		if err := tx.UpdateCompany(ctx, updated); err != nil {
			return err
		}
		return tx.InsertEvent(ctx, newEvent(CompanyUpdated, id, updated.UpdatedAt, &updated))
	})
	if err != nil {
		return Company{}, err
	}
	return updated, nil
}

// Delete removes the company with this ID.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.store.InTx(ctx, func(tx Tx) error {
		if err := tx.DeleteCompany(ctx, id); err != nil {
			return err
		}
		return tx.InsertEvent(ctx, newEvent(CompanyDeleted, id, time.Now(), nil))
	})
}
