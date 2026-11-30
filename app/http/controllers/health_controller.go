package controllers

import (
	"context"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// HealthPath is the liveness/readiness probe; it runs without a session and
// stays up during maintenance mode.
const HealthPath = "/up"

type HealthController struct {
}

func NewHealthController() *HealthController {
	return &HealthController{}
}

// Show answers 200 when the database is reachable, 503 otherwise.
func (r *HealthController) Show(ctx http.Context) http.Response {
	if err := pingDatabase(); err != nil {
		facades.Log().Errorf("health check: database: %v", err)
		return ctx.Response().Json(http.StatusServiceUnavailable, http.Json{"status": "down"})
	}

	return ctx.Response().Json(http.StatusOK, http.Json{"status": "ok"})
}

func pingDatabase() error {
	db, err := facades.Orm().DB()
	if err != nil {
		return err
	}

	pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	return db.PingContext(pingCtx)
}
