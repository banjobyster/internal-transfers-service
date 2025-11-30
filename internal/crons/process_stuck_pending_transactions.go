package crons

import (
	"context"
	"internal-transfers/internal/models"
	"internal-transfers/internal/repository"
	"internal-transfers/internal/workers"
	"log"
	"time"
)

const (
	SCHEDULE_FREQUENCY = 30 // 30 seconds for tests
	BATCH_LIMIT        = 1000
)

type ProcessStuckPendingTransactionsCronJob struct {
	repo                 *repository.Repository
	transactionProcessor *workers.TransactionProcessor
}

func NewProcessStuckPendingTransactionsCronJob(repo *repository.Repository, transactionProcessor *workers.TransactionProcessor) *ProcessStuckPendingTransactionsCronJob {
	return &ProcessStuckPendingTransactionsCronJob{repo: repo, transactionProcessor: transactionProcessor}
}

func (c *ProcessStuckPendingTransactionsCronJob) Name() string {
	return "PROCESS_STUCK_PENDING_TRANSACTIONS"
}

func (c *ProcessStuckPendingTransactionsCronJob) Schedule() time.Duration {
	return SCHEDULE_FREQUENCY * time.Second
}

func (c *ProcessStuckPendingTransactionsCronJob) Run() {
	logPrefix := "[CRON:" + c.Name() + "]"
	log.Println(logPrefix, "Running cron")

	pendingTxs, err := c.repo.GetTransactionsByStatus(
		context.Background(),
		models.TransactionPending,
		BATCH_LIMIT,
		SCHEDULE_FREQUENCY,
	)
	if err != nil {
		log.Printf("%s failed to fetch pending transactions: %v", logPrefix, err)
		return
	}
	if len(pendingTxs) == 0 {
		log.Printf("%s 0 transactions stuck in pending state created in before %d seconds from now", logPrefix, SCHEDULE_FREQUENCY)
		return
	}

	for _, tx := range pendingTxs {
		c.transactionProcessor.Submit(tx.ID)
	}

	log.Printf("%s Scheduled %d pending transactions for processing", logPrefix, len(pendingTxs))
}
