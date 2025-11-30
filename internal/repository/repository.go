package repository

import (
	"context"
	"internal-transfers/internal/models"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// BeginTx starts a new database transaction.
func (r *Repository) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return r.db.BeginTx(ctx, pgx.TxOptions{})
}

// CreateAccount inserts a new account and returns its generated ID.
func (r *Repository) CreateAccount(ctx context.Context, acc *models.Account) error {
	query := `
		INSERT INTO accounts (id, balance, reserved_balance)
		VALUES ($1, $2, $3)
		RETURNING id;
	`

	err := r.db.QueryRow(ctx, query,
		acc.ID,
		acc.Balance,
		acc.ReservedBalance,
	).Scan(&acc.ID)

	return err
}

// GetAccount retrieves an account by ID.
func (r *Repository) GetAccount(ctx context.Context, id int) (*models.Account, error) {
	query := `
		SELECT id, balance, reserved_balance
		FROM accounts
		WHERE id = $1;
	`

	var acc models.Account
	var balance string
	var reservedBal string

	err := r.db.QueryRow(ctx, query, id).Scan(&acc.ID, &balance, &reservedBal)
	if err != nil {
		return nil, err
	}

	acc.Balance, err = decimal.NewFromString(balance)
	if err != nil {
		return nil, err
	}
	acc.ReservedBalance, err = decimal.NewFromString(reservedBal)
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

// GetAccountForUpdate retrieves an account by ID with a FOR UPDATE lock.
func (r *Repository) GetAccountForUpdate(ctx context.Context, tx pgx.Tx, id int) (*models.Account, error) {
	query := `
		SELECT id, balance, reserved_balance
		FROM accounts
		WHERE id = $1
		FOR UPDATE;
	`

	var acc models.Account
	var balance string
	var reserved string

	err := tx.QueryRow(ctx, query, id).Scan(&acc.ID, &balance, &reserved)
	if err != nil {
		return nil, err
	}

	acc.Balance, err = decimal.NewFromString(balance)
	if err != nil {
		return nil, err
	}
	acc.ReservedBalance, err = decimal.NewFromString(reserved)
	if err != nil {
		return nil, err
	}

	return &acc, nil
}

// UpdateAccount updates balance and reserved_balance for an account inside a transaction.
func (r *Repository) UpdateAccount(ctx context.Context, tx pgx.Tx, acc *models.Account) error {
	query := `
		UPDATE accounts
		SET balance = $1, reserved_balance = $2
		WHERE id = $3;
	`
	_, err := tx.Exec(ctx, query, acc.Balance, acc.ReservedBalance, acc.ID)
	return err
}

// CreateTransaction inserts a new transaction row inside a transaction.
func (r *Repository) CreateTransaction(ctx context.Context, tx pgx.Tx, tr *models.Transaction) error {
	query := `
		INSERT INTO transactions (id, source_account_id, destination_account_id, amount, status)
		VALUES ($1, $2, $3, $4, $5);
	`
	_, err := tx.Exec(ctx, query, tr.ID, tr.SourceAccountID, tr.DestinationAccountID, tr.Amount, tr.Status)
	return err
}

// GetTransaction retrieves a transaction by ID.
func (r *Repository) GetTransaction(ctx context.Context, id uuid.UUID) (*models.Transaction, error) {
	query := `
		SELECT id, source_account_id, destination_account_id, amount, status, created_at
		FROM transactions
		WHERE id = $1;
	`

	var tr models.Transaction
	var amount string
	var created time.Time

	err := r.db.QueryRow(ctx, query, id).Scan(
		&tr.ID,
		&tr.SourceAccountID,
		&tr.DestinationAccountID,
		&amount,
		&tr.Status,
		&created,
	)
	if err != nil {
		return nil, err
	}

	tr.Amount, err = decimal.NewFromString(amount)
	if err != nil {
		return nil, err
	}
	tr.CreatedAt = created.Format(time.RFC3339)

	return &tr, nil
}

// UpdateTransaction updates the status of a transaction inside a transaction.
func (r *Repository) UpdateTransaction(ctx context.Context, tx pgx.Tx, tr *models.Transaction) error {
	query := `
		UPDATE transactions
		SET status = $1
		WHERE id = $2 AND status != $1;
	`
	_, err := tx.Exec(ctx, query, tr.Status, tr.ID)
	return err
}

func (r *Repository) GetTransactionsByStatus(ctx context.Context, status models.TransactionStatus, limit int, paddingSeconds int) ([]*models.Transaction, error) {
	query := `
		SELECT id
		FROM transactions
		WHERE status = $1
		  AND created_at <= now() - make_interval(secs => $2)
		ORDER BY created_at ASC
		LIMIT $3;
	`

	rows, err := r.db.Query(ctx, query, status, paddingSeconds, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var txs []*models.Transaction
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		txs = append(txs, &models.Transaction{ID: id})
	}

	return txs, nil
}
