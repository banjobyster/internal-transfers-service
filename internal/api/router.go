package api

import (
	"net/http"

	"github.com/julienschmidt/httprouter"
)

func setupRoutes(api *API) http.Handler {
	router := httprouter.New()

	router.GET("/health", api.Health)

	// accounts endpoints
	router.POST("/accounts", api.CreateAccount)
	router.GET("/accounts/:account_id", api.GetAccount)

	// services endpoints
	router.POST("/transactions", api.CreateTransaction)

	return router
}
