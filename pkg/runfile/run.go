package runfile

import (
	"context"
	"log/slog"
	"maps"

	"github.com/nxtcoder17/runfile/pkg/runfile/resolver"
)

type Context struct {
	context.Context
	RunfilePath string
}

type TaskInvocation struct {
	Task string
	Env  map[string]string
	Args []string
}

func RunTask(ctx context.Context, runfile string, inv TaskInvocation) error {
	slog.Debug("[run-task] START", "task", inv.Task)
	defer slog.Debug("[run-task] FINISH", "task", inv.Task)
	r, err := resolver.Load(ctx, runfile)
	if err != nil {
		return err
	}

	maps.Copy(r.Env, inv.Env)
	return r.RunTask(ctx, inv.Task, inv.Args)
}
