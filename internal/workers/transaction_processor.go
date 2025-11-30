package workers

import (
	"context"
	"errors"
	"log"
	"time"

	"internal-transfers/internal/models"
	"internal-transfers/internal/repository"

	"github.com/google/uuid"
)

const (
	THROTTLING_DELAY_MS = 50
	WORKER_COUNT        = 3
	QUEUE_SIZE          = 500

	SUBMIT_MAX_RETRIES        = 3
	SUBMIT_INITIAL_BACKOFF_MS = 50

	LOCAL_CONTEXT_TIMEOUT = 5
)

var ErrQueueFull = errors.New("transaction queue is full, please try again later")

type TransactionProcessor struct {
	repo      *repository.Repository
	jobQueues map[int]chan uuid.UUID
}

// NewTransactionProcessor creates a new TransactionProcessor, initializes the worker pool,
// and starts the worker goroutines.
func NewTransactionProcessor(repo *repository.Repository) *TransactionProcessor {
	tp := &TransactionProcessor{
		repo:      repo,
		jobQueues: make(map[int]chan uuid.UUID, WORKER_COUNT),
	}

	// Initialize job queues and start a goroutine for each worker.
	for i := range WORKER_COUNT {
		workerID := i + 1
		tp.jobQueues[i] = make(chan uuid.UUID, QUEUE_SIZE)
		go tp.worker(workerID, tp.jobQueues[i])
	}

	return tp
}

// Submit finds the worker with the least load and submits the transaction ID to its job queue.
// If all worker queues are full, it retries with an exponential backoff.
// It returns ErrQueueFull if the job cannot be submitted after all retries.
func (tp *TransactionProcessor) Submit(txID uuid.UUID) error {
	for attempt := range SUBMIT_MAX_RETRIES {
		bestWorker := -1
		minLoad := QUEUE_SIZE

		for i := range WORKER_COUNT {
			load := len(tp.jobQueues[i])
			if load < minLoad {
				minLoad = load
				bestWorker = i
			}
		}

		if bestWorker != -1 {
			select {
			case tp.jobQueues[bestWorker] <- txID:
				return nil
			default:
				// The chosen queue was filled by another goroutine in the meantime.
				// We will proceed to the backoff logic and retry.
			}
		}

		// If all queues are full, wait before retrying.
		backoff := time.Duration(SUBMIT_INITIAL_BACKOFF_MS) * time.Millisecond * (1 << attempt)
		time.Sleep(backoff)
	}

	return ErrQueueFull
}

func (tp *TransactionProcessor) worker(_ int, jobQueue <-chan uuid.UUID) {
	ticker := time.NewTicker(THROTTLING_DELAY_MS * time.Millisecond)
	defer ticker.Stop()

	for txID := range jobQueue {
		// Wait for the next tick before processing the job.
		<-ticker.C

		tp.processTransaction(txID)
	}
}

// processTransaction simulates async processing like in a distributed system
func (tp *TransactionProcessor) processTransaction(txID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := tp.repo.BeginTx(ctx)
	if err != nil {
		log.Printf("pseudoAsyncTransactionProcessing: failed to start tx: %v\n", err)
		return
	}
	defer tx.Rollback(ctx)

	// Fetch transaction
	tr, err := tp.repo.GetTransaction(ctx, txID)
	if err != nil {
		log.Printf("pseudoAsyncTransactionProcessing: failed to fetch transaction %s: %v\n", txID.String(), err)
		tx.Rollback(ctx)
		return
	}

	// Fetch both accounts FOR UPDATE in sorted order to avoid deadlock
	var srcAcc, destAcc *models.Account
	if tr.SourceAccountID < tr.DestinationAccountID {
		srcAcc, err = tp.repo.GetAccountForUpdate(ctx, tx, tr.SourceAccountID)
		if err != nil {
			log.Printf("pseudoAsyncTransactionProcessing: failed src account: %v\n", err)
			tx.Rollback(ctx)
			return
		}
		destAcc, err = tp.repo.GetAccountForUpdate(ctx, tx, tr.DestinationAccountID)
		if err != nil {
			log.Printf("pseudoAsyncTransactionProcessing: failed dest account: %v\n", err)
			tx.Rollback(ctx)
			return
		}
	} else {
		destAcc, err = tp.repo.GetAccountForUpdate(ctx, tx, tr.DestinationAccountID)
		if err != nil {
			log.Printf("pseudoAsyncTransactionProcessing: failed dest account: %v\n", err)
			tx.Rollback(ctx)
			return
		}
		srcAcc, err = tp.repo.GetAccountForUpdate(ctx, tx, tr.SourceAccountID)
		if err != nil {
			log.Printf("pseudoAsyncTransactionProcessing: failed src account: %v\n", err)
			tx.Rollback(ctx)
			return
		}
	}

	// Update transaction status
	tr.Status = models.TransactionSuccess
	if err := tp.repo.UpdateTransaction(ctx, tx, tr); err != nil {
		log.Printf("pseudoAsyncTransactionProcessing: failed update transaction %v\n", err)
		tx.Rollback(ctx)
		return
	}

	// Apply balances
	srcAcc.Balance = srcAcc.Balance.Sub(tr.Amount)
	srcAcc.ReservedBalance = srcAcc.ReservedBalance.Sub(tr.Amount)
	destAcc.Balance = destAcc.Balance.Add(tr.Amount)

	if err := tp.repo.UpdateAccount(ctx, tx, srcAcc); err != nil {
		log.Printf("pseudoAsyncTransactionProcessing: failed update src: %v\n", err)
		tx.Rollback(ctx)
		return
	}
	if err := tp.repo.UpdateAccount(ctx, tx, destAcc); err != nil {
		log.Printf("pseudoAsyncTransactionProcessing: failed update dest: %v\n", err)
		tx.Rollback(ctx)
		return
	}

	// Commit at the end if all went well
	if err := tx.Commit(ctx); err != nil {
		log.Printf("pseudoAsyncTransactionProcessing: failed to commit transaction %v\n", err)
		tx.Rollback(ctx)
		return
	}

	log.Printf("pseudoAsyncTransactionProcessing: transaction %s processed successfully\n", txID.String())
}
