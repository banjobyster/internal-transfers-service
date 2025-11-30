package main

import (
	"context"
	"log"
	"net/http"

	"internal-transfers/internal/api"
	"internal-transfers/internal/config"
	"internal-transfers/internal/crons"
	"internal-transfers/internal/infra/db"
	"internal-transfers/internal/repository"
	"internal-transfers/internal/services"
	"internal-transfers/internal/workers"
)

func main() {
	ctx := context.Background()

	// Load config
	cfg := config.Load()

	// Init DB
	db, err := db.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect db: %v", err)
	}
	defer db.Close()

	// Init services
	repo := repository.NewRepository(db)
	transactionProcessor := workers.NewTransactionProcessor(repo)
	accService := services.NewAccountService(repo)
	trService := services.NewTransferService(repo, transactionProcessor)

	// Init router
	router := api.NewRouter(accService, trService)

	// Register and start crons
	crons.Register(crons.NewProcessStuckPendingTransactionsCronJob(repo, transactionProcessor))
	crons.StartAll()

	log.Println("Server started on :8080")
	if err := http.ListenAndServe(":8080", router); err != nil {
		log.Fatal(err)
	}
}
func init() {
	// TODO: For better traceability, create a custom logger with timestamp, level, file+line and context
	log.SetFlags(log.LstdFlags | log.Lshortfile)
}
