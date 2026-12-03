package main

import (
	"sync"
	"log/slog"
	"gomqtt/logger"
)

func main() {
	var wg sync.WaitGroup
	wg.Add(2)

	if !LoadConf("./config.toml", &CONF) {
		slog.Info("FreeMQTT Broker Load configure fail")
		return
	}
	// init slog
	logger.Logger_init(FreeMQTTDB.nodeid)

	slog.Info("FreeMQTT Broker starting...")
	
	 // 同时启动两个服务
	go startTCPServer(":1883", &wg)
	go startWSServer(":8083", &wg)

	slog.Info("FreeMQTT Broker started")

	wg.Wait()

 }
 