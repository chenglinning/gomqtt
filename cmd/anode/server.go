package main

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"fmt"
	"github.com/gorilla/websocket"
//	"yourmodule/wsnet" // 上一步写的适配器包
)

// ============ 2. TCP 服务：监听 1883 ============
func startTCPServer(addr string, wg *sync.WaitGroup) {
	defer wg.Done()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		slog.Error(fmt.Sprintf("TCP listen on %s failed: %v", addr, err))
	}
	slog.Info(fmt.Sprintf("TCP server listening on %s", addr))
	for {
		conn, err := ln.Accept()
		if err != nil {
			slog.Error(fmt.Sprintf("TCP accept error: %v", err))
			continue
		}
		if tcpConn, ok := conn.(*net.TCPConn); ok {
			tcpConn.SetNoDelay(true)
		}
		s := NewSession(conn)
		s.Loop()
	}
}

// ============ 3. WebSocket 服务：监听 8083 ============
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // 生产环境请做严格校验
	},
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error(fmt.Sprintf("websocket upgrade failed: %v", err))
		return
	}
	// 关键：包装成 net.Conn，再复用同一套业务逻辑
	conn := NewWSConn(ws)
	s := NewSession(conn)
	s.Loop()
}

func startWSServer(addr string, wg *sync.WaitGroup) {
	defer wg.Done()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", wsHandler)

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}
	slog.Info(fmt.Sprintf("WebSocket server listening on %s", addr))

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error(fmt.Sprintf("WebSocket server error: %v", err))
	}
}
