package jobs

import (
	"fmt"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/spf13/cast"
)

// QueueHeartbeat is the queue's test job (services.AdminAlerts): a worker
// running it is the proof the queue moves, whatever the driver.
//
// Args: the queue_heartbeats row id.
type QueueHeartbeat struct{}

func (r *QueueHeartbeat) Signature() string {
	return "queue_heartbeat"
}

func (r *QueueHeartbeat) Handle(args ...any) error {
	if len(args) != 1 {
		return fmt.Errorf("queue_heartbeat: expected 1 argument, got %d", len(args))
	}
	_, err := facades.Orm().Query().Table("queue_heartbeats").Where("id", cast.ToUint(args[0])).
		Update(map[string]any{"seen_at": carbon.NewDateTime(carbon.Now())})

	return err
}
