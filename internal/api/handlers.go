package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"internal-transfers/internal/models"
	"internal-transfers/internal/services"

	"github.com/julienschmidt/httprouter"
)

const (
	CONTEXT_TIMEOUT_GLOBAL = 5 // in seconds
)

type API struct {
	accService *services.AccountService
	trService  *services.TransferService
}

func NewRouter(acc *services.AccountService, tr *services.TransferService) http.Handler {
	api := &API{
		accService: acc,
		trService:  tr,
	}
	return setupRoutes(api)
}

func (a *API) Health(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (a *API) CreateAccount(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req models.CreateAccountRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	resp, err := a.accService.CreateAccount(r.Context(), &req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

func (a *API) GetAccount(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
	id := ps.ByName("account_id")
	req := &models.GetAccountRequest{
		AccountID: id,
	}

	resp, err := a.accService.GetAccount(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if resp == nil || resp.AccountID == "" {
		http.Error(w, "account not found", http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(resp)
}

func (a *API) CreateTransaction(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req models.CreateTransactionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), CONTEXT_TIMEOUT_GLOBAL*time.Second)
	defer cancel()

	resp, err := a.trService.CreateTransaction(ctx, &req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}
