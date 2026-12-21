package commands

import (
	"fmt"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
)

// RemindersSend sends the Reminders app's reminders that are due.
// Scheduled every minute; each reminder is claimed atomically, so several
// instances never send one twice.
type RemindersSend struct{}

func (r *RemindersSend) Signature() string {
	return "reminders:send"
}

func (r *RemindersSend) Description() string {
	return "Send the reminders that are due"
}

func (r *RemindersSend) Extend() command.Extend {
	return command.Extend{}
}

func (r *RemindersSend) Handle(ctx console.Context) error {
	sent, err := services.NewReminderService().SendDue()
	if err != nil {
		ctx.Error(err.Error())
		return err
	}
	if sent > 0 {
		ctx.Info(fmt.Sprintf("%d reminder(s) sent", sent))
	}

	return nil
}

// TasksNotifyDue tells assignees when a task falls due or is overdue, once
// per task. Scheduled every five minutes; each task is claimed atomically.
type TasksNotifyDue struct{}

func (r *TasksNotifyDue) Signature() string {
	return "tasks:notify-due"
}

func (r *TasksNotifyDue) Description() string {
	return "Tell assignees about tasks that fell due"
}

func (r *TasksNotifyDue) Extend() command.Extend {
	return command.Extend{}
}

func (r *TasksNotifyDue) Handle(ctx console.Context) error {
	told, err := services.NewTaskService().NotifyDue()
	if err != nil {
		ctx.Error(err.Error())
		return err
	}
	if told > 0 {
		ctx.Info(fmt.Sprintf("%d assignee(s) told", told))
	}

	return nil
}
