//go:build !windows

package main

import "context"

// runJob writes in this process: on a Mac, flash.Open asks for the password through authopen when it needs to.
func (a *App) runJob(ctx context.Context, j *job, rep report) (bool, error) { return j.run(ctx, rep) }

// helperMain runs the elevated helper; there is none outside Windows.
func helperMain() bool { return false }

// startLog leaves the log on standard error, which macOS keeps with the app's other output.
func startLog() {}
