package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

var NodeID string = "A9"

// ANSI 颜色码
const (
	reset   = "\033[0m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	blue    = "\033[34m"
	magenta = "\033[35m"
	cyan    = "\033[36m"
	gray    = "\033[90m" // 亮黑，常用作灰色
	bold    = "\033[1m"
)

// 按级别配置颜色
var levelColors = map[slog.Level]string{
	slog.LevelDebug: green,
	slog.LevelInfo:  blue,
	slog.LevelWarn:  yellow,
	slog.LevelError: red,
}

type colorHandler struct {
	mu    *sync.Mutex
	w     io.Writer
	level slog.Leveler
	color bool // 是否输出颜色（写文件时可关掉）
}

func NewColorHandler(w io.Writer, level slog.Leveler, useColor bool) *colorHandler {
	return &colorHandler{mu: &sync.Mutex{}, w: w, level: level, color: useColor}
}

func (h *colorHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.level.Level()
}

func (h *colorHandler) Handle(_ context.Context, r slog.Record) error {
	// 1. 级别颜色
	lvlColor, ok := levelColors[r.Level]
	if !ok {
		lvlColor = magenta // 自定义级别兜底
	}

	// 2. 时间（灰色）
	ts := r.Time.Format("2006-01-02 15:04:05.000")

	// 3. 源码
	src := ""
	if s := r.Source(); s != nil {
		src = fmt.Sprintf("%s:%d", filepath.Base(s.File), s.Line)
	}

	// 4. 消息
	msg := r.Message

	// 5. 组装
	var line string
	if h.color {
		line = fmt.Sprintf("%s%s %s%s%s %s%-1s%s %s%s%s %s\n", green, NodeID,
			gray, ts, reset,
			lvlColor+bold, r.Level.String()[:1], reset,
			cyan, src, reset,
			msg,
		)
	} else {
		line = fmt.Sprintf("%s %s %-1s %s %s\n", NodeID, ts, r.Level.String()[:1], src, msg)
	}

	r.Attrs(func(a slog.Attr) bool {
		if h.color {
			line = line[:len(line)-1] + fmt.Sprintf(" %s%s=%v%s\n", magenta, a.Key, a.Value.Any(), reset)
		} else {
			line = line[:len(line)-1] + fmt.Sprintf(" %s=%v\n", a.Key, a.Value.Any())
		}

		return true
	})

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.w, line)
	return err
}

func (h *colorHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *colorHandler) WithGroup(string) slog.Handler      { return h }

func Logger_init(nodeid string) {
	NodeID = nodeid
	freemqtt_logger := slog.New(NewColorHandler(os.Stdout, slog.LevelDebug, true))
	slog.SetDefault(freemqtt_logger)
}

func Debug(format string, args ...any) {
	slog.Debug(fmt.Sprintf(format, args...))
}

func Info(format string, args ...any) {
	slog.Info(fmt.Sprintf(format, args...))
}

func Warn(format string, args ...any) {
	slog.Warn(fmt.Sprintf(format, args...))
}

func Error(format string, args ...any) {
	slog.Error(fmt.Sprintf(format, args...))
}
