package main
import (
    "sync"
//	"time"
//	"github.com/ugorji/go/codec"
)

type TaskID = byte

const (
	APP_IncSentMsgCount TaskID = iota
	APP_Dispatch
	APP_BroadcastUpstream
)

type Task struct {
	id TaskID
	data any
}

type APPWorker struct {
	app *MQTTApp
	taskChan  chan Task  
    mu sync.Mutex // muxex lock
}



