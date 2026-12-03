package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// customHandler 自定义 slog.Handler
type customHandler struct {
	mu     *sync.Mutex
	w      io.Writer
	level  slog.Leveler
	attrs  []slog.Attr // 通过 WithAttrs 附加的固定属性
	groups []string    // 当前 group 前缀
}

func NewCustomHandler(w io.Writer, level slog.Leveler) *customHandler {
	return &customHandler{
		mu:    &sync.Mutex{},
		w:     w,
		level: level,
	}
}

// Enabled 控制某级别是否输出
func (h *customHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.level.Level()
}

// Handle 是核心：决定每条日志怎么格式化
func (h *customHandler) Handle(_ context.Context, r slog.Record) error {
	// 时间
	ts := r.Time.Format("2006-01-02 15:04:05.000")

	// 级别
	lvl := r.Level.String()

	// 源码 文件:行号
	// var src string
	if r.PC != 0 {
		fs := r.Clone() // 借用 Source 计算方式
		_ = fs
	}

	// 用 r.PC 拿源码位置
	// slog 没直接暴露，可通过 r.Source()（Go 1.22+）或自己算
	srcStr := ""
	if s := r.Source(); s != nil {
		srcStr = fmt.Sprintf("%s:%d", filepath.Base(s.File), s.Line)
	}

	// 消息
	msg := r.Message

	// 组装可变 kv
	var kv string
	r.Attrs(func(a slog.Attr) bool {
		kv += fmt.Sprintf(" %s=%v", a.Key, a.Value.Any())
		return true
	})

	line := fmt.Sprintf("[%s %s %s] %s%s\n", lvl[:1], ts,  srcStr, msg, kv)

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.w, line)
	return err
}

// WithAttrs：返回带固定属性的新 handler
func (h *customHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	newAttrs := append([]slog.Attr{}, h.attrs...)
	newAttrs = append(newAttrs, attrs...)
	return &customHandler{
		mu:     h.mu,
		w:      h.w,
		level:  h.level,
		attrs:  newAttrs,
		groups: h.groups,
	}
}

// WithGroup：加入 group 前缀
func (h *customHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	ng := append([]string{}, h.groups...)
	ng = append(ng, name)
	return &customHandler{
		mu:     h.mu,
		w:      h.w,
		level:  h.level,
		attrs:  h.attrs,
		groups: ng,
	}
}

func main() {
	logger := slog.New(NewCustomHandler(os.Stdout, slog.LevelDebug))
	slog.SetDefault(logger)

	slog.Info("hello", "user", "alice", "age", 18)
	slog.Debug("debug message")
	slog.Error("error message")
	slog.Warn("warning message")

}