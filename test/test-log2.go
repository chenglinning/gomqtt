package main

import (
    "fmt"
    "log/slog"
    "os"
    "path/filepath"
)

func main() {
    logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
        AddSource: true,
        Level:     slog.LevelDebug,
        ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
            if len(groups) > 0 {
                return a
            }
            switch a.Key {
            case slog.SourceKey:
                if src, ok := a.Value.Any().(*slog.Source); ok {
                    return slog.String("source", fmt.Sprintf("%s:%d", filepath.Base(src.File), src.Line))
                }
            case slog.TimeKey:
                return slog.String("time", a.Value.Time().Format("2006-01-02 15:04:05.000"))
            }
            return a
        },
    }))
    slog.SetDefault(logger)

    slog.Info("hello", "user", "alice")
    slog.Debug("debug message")
}