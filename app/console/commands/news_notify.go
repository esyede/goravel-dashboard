package commands

import (
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
)

// NewsNotify tells members about articles whose publication time has come
// (D23). Scheduled every minute; safe to run on several instances at once.
type NewsNotify struct{}

func (r *NewsNotify) Signature() string {
	return "news:notify"
}

func (r *NewsNotify) Description() string {
	return "Notify members of newly published news articles"
}

func (r *NewsNotify) Extend() command.Extend {
	return command.Extend{}
}

func (r *NewsNotify) Handle(ctx console.Context) error {
	articles, notified, err := services.NewNewsService().NotifyDue()
	if err != nil {
		ctx.Error(err.Error())
		return err
	}
	if articles > 0 {
		ctx.Info(services.NewsNotifySummary(articles, notified))
	}

	return nil
}
