package controllers

import (
	"context"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

// HealthPath is the liveness probe and ReadyPath the readiness probe. Both
// run without a session and stay up during maintenance mode.
const (
	HealthPath = "/up"
	ReadyPath  = "/ready"
)

type HealthController struct {
}

func NewHealthController() *HealthController {
	return &HealthController{}
}

// Show is liveness: 200 while the process serves requests, with no
// dependency checked. A database blip must not make the orchestrator
// restart every instance at once; that is what readiness is for.
func (r *HealthController) Show(ctx http.Context) http.Response {
	return ctx.Response().Json(http.StatusOK, http.Json{"status": "ok"})
}

// Ready is readiness: 200 when the instance can take traffic, 503 while it
// is shutting down (so the load balancer stops sending requests before the
// listener closes) or when the database does not answer.
func (r *HealthController) Ready(ctx http.Context) http.Response {
	if support.Draining() {
		return ctx.Response().Json(http.StatusServiceUnavailable, http.Json{"status": "draining"})
	}
	if err := pingDatabase(); err != nil {
		facades.Log().Errorf("readiness: database: %v", err)
		return ctx.Response().Json(http.StatusServiceUnavailable, http.Json{"status": "down", "database": "down"})
	}

	return ctx.Response().Json(http.StatusOK, http.Json{"status": "ok", "database": "ok"})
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
