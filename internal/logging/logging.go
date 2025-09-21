package logging

import (
	"log/slog"
	"os"
	"sync/atomic"
)

var (
	levelVar slog.LevelVar
	logger   atomic.Pointer[slog.Logger]
)

func init() {
	levelVar.Set(slog.LevelInfo)
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level:     &levelVar,
		AddSource: false,
	})
	logger.Store(slog.New(handler))
}

// Logger returns the process-wide slog.Logger instance.
func Logger() *slog.Logger {
	return logger.Load()
}

// SetLevel updates the minimum log level for the global logger.
func SetLevel(level slog.Level) {
	levelVar.Set(level)
}

// SetHandler swaps the underlying handler used by the global logger.
func SetHandler(handler slog.Handler) {
	logger.Store(slog.New(handler))
}

// With returns a derived logger with the supplied attributes.
func With(args ...any) *slog.Logger {
	return Logger().With(args...)
}

// Level returns the currently configured log level.
func Level() slog.Level {
	return levelVar.Level()
}
