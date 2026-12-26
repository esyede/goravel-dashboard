package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/bootstrap"
)

// Graceful shutdown budget: HTTP drains first, then cron and queue jobs.
// Keep the sum below the supervisor's stop timeout (75s).
const (
	httpShutdownTimeout       = 15 * time.Second
	backgroundShutdownTimeout = 45 * time.Second
)

func main() {
	// Compile-in lang/, resources/views/ and public/ for single-binary deploys.
	support.Embedded = embeddedAssets

	// A bad APP_KEY stops the framework with exit code 0; fail loudly instead.
	if err := support.CheckAppKey(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Refusing to start: "+err.Error())
		os.Exit(1)
	}

	// This bootstraps the framework and gets it ready for use.
	// `./server artisan …` runs the command and exits inside Boot().
	bootstrap.Boot()

	// Unsafe settings stop a production server before it takes traffic.
	problems, warnings := support.Preflight()
	for _, warning := range warnings {
		facades.Log().Warning("config: " + warning)
	}
	if len(problems) > 0 {
		for _, problem := range problems {
			facades.Log().Error("config: " + problem)
			fmt.Fprintln(os.Stderr, "Refusing to start: "+problem)
		}
		os.Exit(1)
	}

	facades.Log().Info("server " + support.AppVersion + " starting")

	// Announce this server so app:restore refuses to run beside it.
	stopBeat := make(chan struct{})
	beatDone := services.StartInstanceBeat(stopBeat)

	// One binary runs every process: HTTP server, queue worker and scheduler.
	// Toggle the background processes per instance with RUN_QUEUE_WORKER /
	// RUN_SCHEDULER (e.g. scale web replicas, keep one worker+scheduler).
	var worker queue.Worker
	if facades.Config().EnvBool("RUN_QUEUE_WORKER", true) && facades.Config().GetString("queue.default") != "sync" {
		worker = facades.Queue().Worker(queue.Args{Tries: 3})
		go func() {
			if err := worker.Run(); err != nil {
				facades.Log().Errorf("Queue worker error: %v", err)
			}
		}()
	}

	runScheduler := facades.Config().EnvBool("RUN_SCHEDULER", true) && len(facades.Schedule().Events()) > 0
	if runScheduler {
		go facades.Schedule().Work()
	}

	// goravel/fiber serves without connection deadlines; set them first.
	if err := support.ApplyServerTimeouts(facades.Route(), support.ConfiguredServerTimeouts()); err != nil {
		facades.Log().Errorf("HTTP server: %v", err)
		fmt.Fprintln(os.Stderr, "Refusing to start: "+err.Error())
		os.Exit(1)
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- facades.Route().Run()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	exitCode := 0
	select {
	case <-quit:
	case err := <-serverErr:
		// The HTTP server could not start (e.g. port in use) or stopped: exit
		// non-zero so the supervisor restarts us instead of idling forever.
		facades.Log().Errorf("Route Run error: %v", err)
		exitCode = 1
	}

	// /ready turns 503 at once; with SHUTDOWN_DRAIN_SECONDS set, the
	// listener stays open that long so the load balancer sees the instance
	// leave before connections are refused.
	support.StartDraining()
	if drain := facades.Config().GetInt("http.shutdown_drain", 0); drain > 0 && exitCode == 0 {
		time.Sleep(time.Duration(drain) * time.Second)
	}

	// Stop accepting requests first; lingering idle connections are dropped
	// after httpShutdownTimeout so a stuck client can't hold the process.
	httpCtx, cancelHTTP := context.WithTimeout(context.Background(), httpShutdownTimeout)
	defer cancelHTTP()
	if err := facades.Route().Shutdown(httpCtx); err != nil {
		facades.Log().Warningf("Route Shutdown: %v", err)
	}

	// Then let running cron jobs and in-flight queue jobs finish, both within
	// one budget: a job still running after it is left to the supervisor's
	// kill, and a job left reserved that way is handed out again after the
	// queue connection's retry_after.
	background, cancelBackground := context.WithTimeout(context.Background(), backgroundShutdownTimeout)
	defer cancelBackground()
	var stopped sync.WaitGroup
	if runScheduler {
		stopped.Go(func() {
			if err := facades.Schedule().Shutdown(background); err != nil {
				facades.Log().Errorf("Schedule Shutdown error: %v", err)
			}
		})
	}
	if worker != nil {
		stopped.Go(func() {
			if err := worker.Shutdown(); err != nil {
				facades.Log().Errorf("Queue Shutdown error: %v", err)
			}
		})
	}
	done := make(chan struct{})
	go func() {
		stopped.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-background.Done():
		facades.Log().Warningf("shutdown: background jobs still running after %s; exiting", backgroundShutdownTimeout)
		exitCode = 1
	}

	close(stopBeat)
	select {
	case <-beatDone:
	case <-time.After(5 * time.Second):
	}

	os.Exit(exitCode)
}
