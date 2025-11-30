package models

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Account struct {
	ID              int             `json:"account_id"`
	Balance         decimal.Decimal `json:"balance"`
	ReservedBalance decimal.Decimal `json:"reserved_balance"`
	Transactions    []*Transaction  `json:"transactions,omitempty"`
}

type Transaction struct {
	ID                   uuid.UUID         `json:"id"`
	SourceAccountID      int               `json:"source_account_id"`
	DestinationAccountID int               `json:"destination_account_id"`
	Amount               decimal.Decimal   `json:"amount"`
	Status               TransactionStatus `json:"status"`
	CreatedAt            string            `json:"created_at,omitempty"`
}

type TransactionStatus string

const (
	TransactionPending TransactionStatus = "PENDING"
	TransactionSuccess TransactionStatus = "SUCCESS"
	TransactionFailed  TransactionStatus = "FAILED"
)
