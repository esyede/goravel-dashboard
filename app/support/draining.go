package support

import "sync/atomic"

var draining atomic.Bool

// StartDraining marks the instance as shutting down: /ready answers 503
// from now on while requests in flight still complete.
func StartDraining() {
	draining.Store(true)
}

// Draining reports whether shutdown has begun.
func Draining() bool {
	return draining.Load()
}

// StopDraining undoes StartDraining (tests).
func StopDraining() {
	draining.Store(false)
}
