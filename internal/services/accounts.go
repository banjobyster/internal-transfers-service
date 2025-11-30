package services

import (
	"context"
	"fmt"
	"internal-transfers/internal/models"
	"internal-transfers/internal/repository"
	"strconv"

	"github.com/shopspring/decimal"
)

type AccountService struct {
	repo *repository.Repository
}

func NewAccountService(repo *repository.Repository) *AccountService {
	return &AccountService{repo: repo}
}

func (s *AccountService) CreateAccount(ctx context.Context, req *models.CreateAccountRequest) (*models.CreateAccountResponse, error) {
	accID, err := strconv.Atoi(req.AccountID)
	if err != nil {
		return nil, fmt.Errorf("error parsing account id %s: %w", req.AccountID, err)
	}

	balance, err := decimal.NewFromString(req.InitialBalance)
	if err != nil {
		return nil, fmt.Errorf("error parsing initial balance %s: %w", req.InitialBalance, err)
	}

	if balance.IsNegative() {
		return nil, fmt.Errorf("initial balance cannot be negative for input %s", req.InitialBalance)
	}
	balance = balance.Round(8)

	acc := &models.Account{
		ID:              accID,
		Balance:         balance,
		ReservedBalance: decimal.Zero,
	}
	if err := s.repo.CreateAccount(ctx, acc); err != nil {
		return nil, fmt.Errorf("error creating account with id %s and balance %s: %w", req.AccountID, req.InitialBalance, err)
	}

	return &models.CreateAccountResponse{}, nil
}

func (s *AccountService) GetAccount(ctx context.Context, req *models.GetAccountRequest) (*models.GetAccountResponse, error) {
	accID, err := strconv.Atoi(req.AccountID)
	if err != nil {
		return nil, fmt.Errorf("error parsing account id %s: %w", req.AccountID, err)
	}

	acc, err := s.repo.GetAccount(ctx, accID)
	if err != nil {
		return nil, fmt.Errorf("error getting account %d: %w", accID, err)
	}

	return &models.GetAccountResponse{
		AccountID: strconv.Itoa(acc.ID),
		Balance:   acc.Balance.String(),
	}, nil
}
