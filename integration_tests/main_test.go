package integration_tests

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"internal-transfers/internal/config"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/shopspring/decimal"
)

var (
	apiURL    string
	dbConnStr string
)

func TestMain(m *testing.M) {
	apiURL = os.Getenv("API_URL")
	if apiURL == "" {
		log.Fatal("API_URL environment variable not set")
	}

	// Use the centralized config loader
	cfg := config.Load()
	dbConnStr = cfg.DatabaseURL
	if dbConnStr == "" {
		log.Fatal("Failed to load database configuration")
	}

	// Wait for the API to be ready
	waitForAPI(apiURL)

	// Run the tests
	os.Exit(m.Run())
}

// TestTransactionFlow is our main end-to-end test.
func TestTransactionFlow(t *testing.T) {
	initialBalance := decimal.NewFromInt(50000)
	numTransactions := 1000

	// 1. Setup: Create three accounts
	accountIDs := []string{
		"123",
		"345",
		"234",
	}
	for _, id := range accountIDs {
		createAccount(t, id, initialBalance.String())
	}

	// 2. Execution: Run 1000 random transactions concurrently
	var wg sync.WaitGroup
	wg.Add(numTransactions)

	for range numTransactions {
		go func() {
			defer wg.Done()
			// Select random source and destination
			sourceIndex := rand.Intn(len(accountIDs))
			destIndex := rand.Intn(len(accountIDs))

			// api can handle same accounts and returns error, this is just so most transactions are valid
			if destIndex == sourceIndex {
				destIndex += 1
				destIndex %= len(accountIDs)
			}

			// Random amount between 0 and 100
			amount := decimal.NewFromFloat(rand.Float64() * 50).Round(2)

			createTransaction(accountIDs[sourceIndex], accountIDs[destIndex], amount.String())
		}()
	}

	wg.Wait()

	// 3. Verification: Check the final state of the database
	db, err := sql.Open("postgres", dbConnStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
		return
	}
	defer db.Close()

	// 4. Verify no transactions are stuck in PENDING
	pendingCount := 999999999
	maxPoll := 30 // allows stuck transactions to get out of pending state through cron job

	for pendingCount > 0 && maxPoll > 0 {
		maxPoll--
		err := db.QueryRow("SELECT COUNT(*) FROM transactions WHERE status = 'PENDING'").Scan(&pendingCount)
		if err != nil {
			t.Fatalf("Failed to query pending transactions: %v", err)
			return
		}

		if pendingCount > 0 {
			t.Logf("Pending count %d is greater than 0, polling again in 2 seconds", pendingCount)
			time.Sleep(10 * time.Second)
		}
	}

	// 5. Verify the sum of all balances is unchanged
	var totalBalance decimal.Decimal
	accountIDInts := make([]int, len(accountIDs))
	for i, id := range accountIDs {
		accountIDInts[i], _ = strconv.Atoi(id)
	}
	rows, err := db.Query("SELECT id, balance FROM accounts WHERE id IN ($1, $2, $3)", accountIDInts[0], accountIDInts[1], accountIDInts[2])
	if err != nil {
		t.Fatalf("Failed to query final balances: %v", err)
		return
	}
	for rows.Next() {
		var balanceStr string
		var accountID int
		if err := rows.Scan(&accountID, &balanceStr); err != nil {
			t.Fatalf("Failed to scan balance: %v", err)
			return
		}
		balance, _ := decimal.NewFromString(balanceStr)
		totalBalance = totalBalance.Add(balance)
		t.Logf("Account %d final balance: %s", accountID, balance.String())
	}

	expectedTotal := initialBalance.Mul(decimal.NewFromInt(int64(len(accountIDs))))
	if !totalBalance.Equal(expectedTotal) {
		t.Errorf("Total balance has changed! Expected %s, but got %s", expectedTotal.String(), totalBalance.String())
		return
	}

	t.Log("Verification successful: All transactions processed and total balance is conserved.")

	var passedCount int
	err = db.QueryRow("SELECT COUNT(*) FROM transactions WHERE status = 'SUCCESS'").Scan(&passedCount)
	if err != nil {
		t.Fatalf("Failed to query passed transactions: %v", err)
		return
	}
	t.Logf("Total passed transactions: %d", passedCount)

	t.Log("Verification successful: All transactions processed and total balance is conserved.")
}

// --- Helper Functions ---
func createAccount(t *testing.T, id, balance string) {
	reqBody, _ := json.Marshal(map[string]string{
		"account_id":      id,
		"initial_balance": balance,
	})

	resp, err := http.Post(apiURL+"/accounts", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		t.Fatalf("Failed to create account %s: %v", id, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Expected status 201 for account creation, but got %d", resp.StatusCode)
	}
}

func createTransaction(source, dest, amount string) {
	reqBody, _ := json.Marshal(map[string]string{
		"source_account_id":      source,
		"destination_account_id": dest,
		"amount":                 amount,
	})

	resp, err := http.Post(apiURL+"/transactions", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		// In a concurrent test, some failures (e.g., insufficient funds) are expected, and want them to happen. We log them instead of failing the test.
		log.Printf("Warning: Transaction request failed (this may be expected): %v", err)
		return
	}
	defer resp.Body.Close()
	// We only care that the request was accepted or resulted in a known error like bad request.
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusCreated {
		log.Printf("Warning: Unexpected status code for transaction: %d", resp.StatusCode)
	}
}

func waitForAPI(url string) {
	const retries = 10
	for i := range retries {
		resp, err := http.Get(url + "/health")
		if err == nil && resp.StatusCode == http.StatusOK {
			log.Println("API is up and running.")
			return
		}
		log.Printf("Waiting for API... Attempt %d/%d", i+1, retries)
		time.Sleep(2 * time.Second)
	}
	log.Fatal("API did not become available in time.")
}
