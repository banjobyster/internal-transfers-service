# Internal Transfers System

This project is a Go-based application for facilitating financial transfers between internal accounts, exposed via an HTTP API. It is designed with data integrity, concurrency, and resilience in mind.

### Prerequisites
- Docker (with Compose plugin)

### How to Run

This command will build the Go application, start a Postgres database, and run the application container.
```bash
docker compose up --build
```

The server will start on `http://localhost:8080`. You can check its health with:
```bash
curl http://localhost:8080/health
```

### How to Connect to the Database
You can connect directly to the running Postgres instance using `psql`.
```bash
docker exec -it transfers_db psql -U transfers -d transfers
```

---
### How to Run Integration Tests

The project includes an integration test to validate the system's correctness and resilience under high concurrency.

The test simulates a realistic workload by creating three accounts and then executing 1000 random transactions between them concurrently. Some transactions are expected to fail due to business logic (e.g., insufficient funds), which is a normal part of the simulation.

The core success criterion is that the **total balance** across all accounts remains unchanged at the end of the test, ensuring the system does not create or lose money. It also verifies that no transactions get stuck in a `PENDING` state, confirming the system's fault tolerance.

**To run the tests:**

 In a new terminal, execute the test script:
```bash
chmod +x run-tests.sh
```
```bash
./run-tests.sh
```

**Viewing the Test Logs**

After the script finishes, you can scroll through the terminal output to see the test results. The logs will display the final balance of each account and confirm that the total balance was conserved.

You should see output similar to this:
```log
integration_tester  |     main_test.go:133: Account 1 final balance: 50180.62
integration_tester  |     main_test.go:133: Account 2 final balance: 50314.55
integration_tester  |     main_test.go:133: Account 3 final balance: 49504.83
integration_tester  |     main_test.go:138: Verification successful: All transactions processed and total balance is conserved.
integration_tester  |     main_test.go:146: Total passed transactions: 1000
integration_tester  |     main_test.go:148: Verification successful: All transactions processed and total balance is conserved.
integration_tester  | --- PASS: TestTransactionFlow (21.45s)
```
---

## System Design and Architecture

The system is designed to process transactions in a safe and resilient manner, separating the initial request from the final processing to ensure consistency.

#### Transaction Lifecycle

Transaction processing is handled in two main phases:

1.  **1. Fund Reservation (Synchronous):**
    When a request is made to the `/transactions` endpoint, the system performs the following steps within a single database transaction:
    *   Validates the source and destination accounts and the transfer amount.
    *   It locks both the source and destination account rows to prevent deadlocks (by always locking them in a consistent order based on their ID).
    *   Checks if the source account has sufficient available balance (`balance - reserved_balance`).
    *   **Reserves** the funds by adding the amount to the `reserved_balance` on the source account.
    *   Creates a new transaction record with a `PENDING` status.
    *   The API then immediately responds with the transaction ID and its `PENDING` status.

2.  **2. Fund Transfer (Asynchronous via Worker Pool):**
    *   After the reservation is successful, the transaction ID is submitted to a central `TransactionProcessor`. This processor manages a pool of background workers to handle the final processing.
    *   The system uses a fixed-size worker pool to process transactions concurrently. When a transaction is submitted, it's added to the queue of the least busy worker, providing simple load balancing.
    *   To prevent the system from being overloaded under high traffic, this submission process includes a **backpressure mechanism**. If all worker queues are full, it will retry a few times with an exponential backoff strategy before rejecting the request.
    *   Each worker operates in a **separate database transaction** and safely completes the transfer:
        *   It locks both the source and destination account rows to prevent deadlocks.
        *   It decrements the source account's `balance` and `reserved_balance`.
        *   It increments the destination account's `balance`.
        *   It updates the transaction's status to `SUCCESS`.

#### Fault Tolerance
A background cron job runs periodically to ensure that no transaction gets permanently stuck. It queries the database for transactions that have been in the `PENDING` state for too long and re-schedules them for processing. This adds a layer of resilience against application crashes or transient errors that might interrupt the asynchronous worker.

---

## Assumptions

*   **IDs:** Account IDs are integers, while transaction IDs are UUIDs.
*   **Single Currency:** The system operates under the assumption that all accounts and transactions use the same currency.
*   **Decimal Precision:** All monetary values are handled using a decimal library with a precision of 8 decimal places to avoid floating-point inaccuracies.
*   **In-Memory Worker Pool:** The asynchronous processing is handled by an in-memory worker pool. A `TransactionProcessor` distributes jobs to a fixed number of workers, each with its own queue. This simulates a more robust consumer pattern with load balancing and backpressure, without the overhead of an external message broker like RabbitMQ or Kafka.

---

## API Endpoints & Examples

#### 1. Create Account

Creates a new account with an initial balance.

*   **Endpoint:** `POST /accounts`
*   **Body:**
    ```json
    {
      "account_id": "1",
      "initial_balance": "100.50"
    }
    ```
*   **Example Request:**
    ```bash
    curl --location 'http://localhost:8080/accounts' \
    --header 'Content-Type: application/json' \
    --data '{
        "account_id": "1",
        "initial_balance": "100.50"
    }'
    ```

#### 2. Get Account Balance

Retrieves the current balance for a specified account.

*   **Endpoint:** `GET /accounts/{account_id}`
*   **Example Request:**
    ```bash
    curl --location 'http://localhost:8080/accounts/1'
    ```
*   **Example Response:**
    ```json
    {
      "account_id": "1",
      "balance": "100.5"
    }
    ```

#### 3. Submit a Transaction

Submits a new transfer between two accounts. The transaction is processed asynchronously.

*   **Endpoint:** `POST /transactions`
*   **Body:**
    ```json
    {
      "source_account_id": "1",
      "destination_account_id": "2",
      "amount": "10.25"
    }
    ```
*   **Example Request:**
    *(First, ensure you have created both the source and destination accounts else it will error out).*
    ```bash
    curl --location 'http://localhost:8080/transactions' \
    --header 'Content-Type: application/json' \
    --data '{
        "source_account_id": "1",
        "destination_account_id": "2",
        "amount": "10.25"
    }'
    ```
*   **Example Response:**
    The API immediately returns a `PENDING` status. The actual balance change happens in the background which can be verified by connecting to db.
    ```json
    {
      "transaction_id": "c2eebc99-9c0b-4ef8-bb6d-6bb9bd380a33",
      "status": "PENDING"
    }
    ```

## Further Improvements
While the current system provides a solid foundation for internal transfers, several areas could be enhanced to make it more robust, scalable, and production-ready.

#### 1. Architectural Enhancements
*   **Decouple Services with a Message Broker:** The current in-memory queue and worker pool are tightly coupled to the API service. Replacing this with a persistent message broker would provide durability, scalability and decoupling.
*   **Idempotency in Transaction Submission:** The `POST /transactions` endpoint is not currently idempotent. If a client retries a request due to a network timeout, it could result in a duplicate transfer. This could be solved by requiring clients to provide a unique `Idempotency-Key` in the request header, which the system would use to recognize and safely discard duplicate submissions.
*   **Optimistic Concurrency:** The current structure of locking entire resources is too rigid and makes the system slow. Introducing optimistic concurrency control in calls, and separating DB layer into its own sdk, could help scale it really well.

#### 2. Enhanced Observability
*   Structured logging, introducing correlation ID for traceability, and adding metrics for further monitoring of system,

#### 3. Improved API and Error Handling
*   **Standardized Error Responses:** Instead of returning plain text errors, implement a standardized JSON error format which can provide clients with structured, actionable information. 
*   **API Versioning:** Introduce API versioning (e.g., `/api/v1/accounts`) to allow for future changes without breaking existing client integrations.

#### 4. Operational Robustness
*   **Reconciliation and Audit Jobs:** Create automated background jobs to ensure data integrity over time:
    *   A **Reconciliation Job** could periodically verify that the sum of `reserved_balance` across all accounts matches the sum of amounts for all `PENDING` transactions.
    *   An **Audit Job** could verify the integrity of the entire transaction ledger, ensuring no funds were created or destroyed over a given period.