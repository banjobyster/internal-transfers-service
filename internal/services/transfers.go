package services

import (
	"context"
	"fmt"
	"internal-transfers/internal/models"
	"internal-transfers/internal/repository"
	"internal-transfers/internal/workers"
	"strconv"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type TransferService struct {
	repo                 *repository.Repository
	transactionProcessor *workers.TransactionProcessor
}

func NewTransferService(repo *repository.Repository, transactionProcessor *workers.TransactionProcessor) *TransferService {
	return &TransferService{repo: repo, transactionProcessor: transactionProcessor}
}

// CreateTransaction handles initial validation, reserve, and inserts PENDING transaction into a psudeoAsyncFunction to simulate distributed consumer processing
func (s *TransferService) CreateTransaction(ctx context.Context, req *models.CreateTransactionRequest) (*models.CreateTransactionResponse, error) {
	// Parse account IDs
	srcID, err := strconv.Atoi(req.SourceAccountID)
	if err != nil {
		return nil, fmt.Errorf("invalid source_account_id %s: %w", req.SourceAccountID, err)
	}
	destID, err := strconv.Atoi(req.DestinationAccountID)
	if err != nil {
		return nil, fmt.Errorf("invalid destination_account_id %s: %w", req.DestinationAccountID, err)
	}
	if srcID == destID {
		return nil, fmt.Errorf("source ID cannot be same as destination ID %d", srcID)
	}

	// Parse and validate amount
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return nil, fmt.Errorf("invalid amount %s: %w", req.Amount, err)
	}
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("amount must be positive, got %s", req.Amount)
	}
	amount = amount.Round(8)

	// Start DB transaction
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to start db transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Fetch both accounts FOR UPDATE in sorted order to avoid deadlock
	var srcAcc *models.Account
	if srcID < destID {
		srcAcc, err = s.repo.GetAccountForUpdate(ctx, tx, srcID)
		if err != nil {
			tx.Rollback(ctx)
			return nil, fmt.Errorf("failed to fetch source account %d: %w", srcID, err)
		}
		_, err = s.repo.GetAccountForUpdate(ctx, tx, destID)
		if err != nil {
			tx.Rollback(ctx)
			return nil, fmt.Errorf("failed to fetch destination account %d: %w", destID, err)
		}
	} else {
		_, err = s.repo.GetAccountForUpdate(ctx, tx, destID)
		if err != nil {
			tx.Rollback(ctx)
			return nil, fmt.Errorf("failed to fetch destination account %d: %w", destID, err)
		}
		srcAcc, err = s.repo.GetAccountForUpdate(ctx, tx, srcID)
		if err != nil {
			tx.Rollback(ctx)
			return nil, fmt.Errorf("failed to fetch source account %d: %w", srcID, err)
		}
	}

	available := srcAcc.Balance.Sub(srcAcc.ReservedBalance)
	if available.LessThan(amount) {
		tx.Rollback(ctx)
		return nil, fmt.Errorf("insufficient balance: available %s, requested %s", available.String(), amount.String())
	}

	// Reserve funds
	srcAcc.ReservedBalance = srcAcc.ReservedBalance.Add(amount)
	if err := s.repo.UpdateAccount(ctx, tx, srcAcc); err != nil {
		tx.Rollback(ctx)
		return nil, fmt.Errorf("failed to reserve funds for source account %d: %w", srcID, err)
	}

	// Insert PENDING transaction
	newTx := &models.Transaction{
		ID:                   uuid.New(),
		SourceAccountID:      srcID,
		DestinationAccountID: destID,
		Amount:               amount,
		Status:               models.TransactionPending,
	}
	if err := s.repo.CreateTransaction(ctx, tx, newTx); err != nil {
		tx.Rollback(ctx)
		return nil, fmt.Errorf("failed to create transaction: %w", err)
	}

	if err := s.transactionProcessor.Submit(newTx.ID); err != nil {
		return nil, fmt.Errorf("failed to submit transaction in queue: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &models.CreateTransactionResponse{
		TransactionID: newTx.ID.String(),
		Status:        string(newTx.Status),
	}, nil
}
