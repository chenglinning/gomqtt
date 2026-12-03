package main

import (
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Conn 把 *websocket.Conn 适配成 net.Conn
type Conn struct {
	ws *websocket.Conn

	// 读缓冲：当前 WebSocket 消息还没被 Read 消费完的部分
	readMu  sync.Mutex
	readBuf []byte
	readErr error

	// 写锁：保证同一时刻只有一个写操作
	writeMu sync.Mutex

	// 可选：每次 Write 的最大分片大小
	maxWriteChunk int
}

// 编译期断言：确保 Conn 实现了 net.Conn
var _ net.Conn = (*Conn)(nil)

// NewConn 包装一个已升级的 WebSocket 连接
func NewWSConn(ws *websocket.Conn) *Conn {
	return &Conn{
		ws:            ws,
		maxWriteChunk: 32 * 1024, // 32KB 一片，可按需调整
	}
}

// ---------- net.Conn 接口实现 ----------

// Read 从 WebSocket 消息流中读取字节，填满 p。
// 如果当前消息读完，会继续读下一条消息。
func (c *Conn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	c.readMu.Lock()
	defer c.readMu.Unlock()

	// 1. 如果缓冲区为空，先读一条新消息
	for len(c.readBuf) == 0 {
		if c.readErr != nil {
			return 0, c.readErr
		}
		_, msg, err := c.ws.ReadMessage()
		if err != nil {
			c.readErr = err
			return 0, err
		}
		if len(msg) == 0 {
			// 收到空消息，继续等下一条，避免 Read 返回 0,nil
			continue
		}
		c.readBuf = msg
	}

	// 2. 从缓冲区拷贝数据到 p
	n := copy(p, c.readBuf)
	c.readBuf = c.readBuf[n:]
	return n, nil
}

// Write 把 p 中的数据作为 WebSocket 消息发送。
// 若 p 超过 maxWriteChunk，会拆成多条消息。
func (c *Conn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	total := len(p)
	for len(p) > 0 {
		chunk := p
		if len(chunk) > c.maxWriteChunk {
			chunk = chunk[:c.maxWriteChunk]
		}
		if err := c.ws.WriteMessage(websocket.BinaryMessage, chunk); err != nil {
			return total - len(p), err
		}
		p = p[len(chunk):]
	}
	return total, nil
}

// Close 关闭底层 WebSocket 连接
func (c *Conn) Close() error {
	return c.ws.Close()
}

// LocalAddr 返回本地地址
func (c *Conn) LocalAddr() net.Addr {
	return c.ws.LocalAddr()
}

// RemoteAddr 返回远端地址
func (c *Conn) RemoteAddr() net.Addr {
	return c.ws.RemoteAddr()
}

// SetDeadline 同时设置读写超时
func (c *Conn) SetDeadline(t time.Time) error {
	if err := c.ws.SetReadDeadline(t); err != nil {
		return err
	}
	return c.ws.SetWriteDeadline(t)
}

// SetReadDeadline 设置读超时
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.ws.SetReadDeadline(t)
}

// SetWriteDeadline 设置写超时
func (c *Conn) SetWriteDeadline(t time.Time) error {
	return c.ws.SetWriteDeadline(t)
}

// ---------- 可选：暴露底层连接 ----------

// UnderlyingConn 返回原始的 *websocket.Conn
func (c *Conn) UnderlyingConn() *websocket.Conn {
	return c.ws
}