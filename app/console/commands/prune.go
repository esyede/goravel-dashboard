package commands

import (
	"fmt"
	"sort"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
)

type Prune struct {
}

func (r *Prune) Signature() string {
	return "app:prune"
}

func (r *Prune) Description() string {
	return "Delete expired tokens, old read notifications, failed jobs and audit entries (Settings › Retention)"
}

func (r *Prune) Extend() command.Extend {
	return command.Extend{}
}

func (r *Prune) Handle(ctx console.Context) error {
	result, err := services.NewPruneService().Prune()
	if err != nil {
		return err
	}

	tables := make([]string, 0, len(result))
	for table := range result {
		tables = append(tables, table)
	}
	sort.Strings(tables)

	for _, table := range tables {
		ctx.Info(fmt.Sprintf("%s: %d deleted", table, result[table]))
	}

	return nil
}
