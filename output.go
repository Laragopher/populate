package populate

import (
	"context"
	"log/slog"

	"go.laravel.com/console"
)

// level is the weight of an output line.
type level int

const (
	levelSuccess level = iota
	levelInfo
	levelWarn
	levelError
)

// output prints the progress of a run on the console, or to the application
// log when the run has no console.
type output struct{ console *console.Console }

// line prints text at the level. Errors are printed even under --quiet, as
// the console does.
func (o output) line(ctx context.Context, at level, text string) {
	if o.console == nil {
		slog.Log(ctx, map[level]slog.Level{
			levelSuccess: slog.LevelInfo, levelInfo: slog.LevelInfo, levelWarn: slog.LevelWarn, levelError: slog.LevelError,
		}[at], text)

		return
	}
	switch at {
	case levelSuccess:
		o.console.Success(text)
	case levelInfo:
		o.console.Info(text)
	case levelWarn:
		o.console.Warn(text)
	default:
		o.console.Error(text)
	}
}

// skipped prints the SKIPPED line, with the reason under it when there is one.
func (o output) skipped(ctx context.Context, name, reason string) {
	text := name + "  SKIPPED"
	if reason != "" {
		text += "\n  " + reason
	}
	o.line(ctx, levelInfo, text)
}
