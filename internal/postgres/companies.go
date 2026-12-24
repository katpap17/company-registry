package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/katpap17/company-registry/internal/company"
)

const uniqueViolation = "23505"

// InTx runs fn in a transaction, and commits only if fn returns no error.
func (db *DB) InTx(ctx context.Context, fn func(company.Tx) error) error {
	// Begin transaction
	beginCtx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()
	pgTx, err := db.pool.Begin(beginCtx)
	if err != nil {
		return fmt.Errorf("begin the transaction: %w", err)
	}
	// Rollback if failed to commit
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), db.queryTimeout)
		defer cancel()
		_ = pgTx.Rollback(rollbackCtx)
	}()

	// Run the function
	if err := fn(&tx{pgTx: pgTx, queryTimeout: db.queryTimeout}); err != nil {
		return err
	}
	// Commit
	commitCtx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()
	if err := pgTx.Commit(commitCtx); err != nil {
		return fmt.Errorf("commit the transaction: %w", err)
	}
	return nil
}

func (db *DB) GetCompany(ctx context.Context, id uuid.UUID) (company.Company, error) {
	ctx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()

	return scanCompany(db.pool.QueryRow(ctx, `
		SELECT id, name, description, employees, registered, type, created_at, updated_at
		FROM companies WHERE id = $1`, id))
}

func scanCompany(row pgx.Row) (company.Company, error) {
	var c company.Company
	err := row.Scan(&c.ID, &c.Name, &c.Description, &c.Employees, &c.Registered, &c.Type, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return company.Company{}, company.ErrNotFound
	}
	if err != nil {
		return company.Company{}, fmt.Errorf("get the company: %w", err)
	}
	// pgx returns times in the time zone of the computer.
	c.CreatedAt = c.CreatedAt.UTC()
	c.UpdatedAt = c.UpdatedAt.UTC()
	return c, nil
}

// tx has the queries that run inside a transaction.
type tx struct {
	pgTx         pgx.Tx
	queryTimeout time.Duration
}

func (t *tx) NameExists(ctx context.Context, name string, exceptID uuid.UUID) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	var exists bool
	err := t.pgTx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM companies WHERE lower(name) = lower($1) AND id <> $2)`, name, exceptID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("look for the company name: %w", err)
	}
	return exists, nil
}

func (t *tx) InsertCompany(ctx context.Context, c company.Company) error {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	_, err := t.pgTx.Exec(ctx, `
		INSERT INTO companies (id, name, description, employees, registered, type, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		c.ID, c.Name, c.Description, c.Employees, c.Registered, c.Type, c.CreatedAt, c.UpdatedAt)
	if isNameTaken(err) {
		return company.ErrNameTaken
	}
	if err != nil {
		return fmt.Errorf("insert the company: %w", err)
	}
	return nil
}

func (t *tx) GetCompanyForUpdate(ctx context.Context, id uuid.UUID) (company.Company, error) {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	return scanCompany(t.pgTx.QueryRow(ctx, `
		SELECT id, name, description, employees, registered, type, created_at, updated_at
		FROM companies WHERE id = $1 FOR UPDATE`, id))
}

func (t *tx) UpdateCompany(ctx context.Context, c company.Company) error {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	_, err := t.pgTx.Exec(ctx, `
		UPDATE companies
		SET name = $2, description = $3, employees = $4, registered = $5, type = $6, updated_at = $7
		WHERE id = $1`,
		c.ID, c.Name, c.Description, c.Employees, c.Registered, c.Type, c.UpdatedAt)
	if isNameTaken(err) {
		return company.ErrNameTaken
	}
	if err != nil {
		return fmt.Errorf("update the company: %w", err)
	}
	return nil
}

func (t *tx) DeleteCompany(ctx context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	result, err := t.pgTx.Exec(ctx, `DELETE FROM companies WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete the company: %w", err)
	}
	if result.RowsAffected() == 0 {
		return company.ErrNotFound
	}
	return nil
}

func isNameTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) &&
		pgErr.Code == uniqueViolation && pgErr.ConstraintName == "companies_name_unique"
}
