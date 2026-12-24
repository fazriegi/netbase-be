package cron

import (
	"log/slog"
	"runtime/debug"
)

func safeExecute(jobName string, fn func()) {
	defer func() {
		if err := recover(); err != nil {
			slog.Error("CRON PANIC RECOVERED", "job", jobName, "error", err, "stack", string(debug.Stack()))
		}
	}()
	fn()
}
