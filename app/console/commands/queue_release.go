package commands

import (
	"fmt"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
)

// QueueRelease hands jobs whose worker died with them reserved back to the
// queue (services.ReleaseStaleJobs). Scheduled every five minutes;
// harmless on several instances.
type QueueRelease struct{}

func (r *QueueRelease) Signature() string {
	return "queue:release-stale"
}

func (r *QueueRelease) Description() string {
	return "Make queue jobs reserved by a worker that died available again"
}

func (r *QueueRelease) Extend() command.Extend {
	return command.Extend{}
}

func (r *QueueRelease) Handle(ctx console.Context) error {
	if facades.Config().GetString("queue.default") != "database" {
		return nil
	}
	released, err := services.ReleaseStaleJobs(services.StaleJobAfter)
	if err != nil {
		ctx.Error(err.Error())
		return err
	}
	if released > 0 {
		message := fmt.Sprintf("queue: released %d job(s) reserved for over %s by a worker that stopped", released, services.StaleJobAfter)
		facades.Log().Warning(message)
		ctx.Info(message)
	}

	return nil
}
