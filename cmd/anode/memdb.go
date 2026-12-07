package main

import (
   "fmt"
	"time"
	"uuid"
    "sync"
    "log/slog"
	"gomqtt/mqttp"
	"gomqtt/xnode"
	"gomqtt/licenses"
)

const BridgeAppID = "bridge@freemqtt"
type AppID = string
type NodeID = string
var CONF Config

type MemDB struct {
    apps map[AppID]*MQTTApp
    nodeid NodeID
    license *licenses.License
    conn_num int
    start_at int64
    mu sync.RWMutex
}

var FreeMQTTDB *MemDB 
var AnodeAllowMessages Set[mqttp.Topic]
var BnodeAllowMessages Set[mqttp.Topic]

func init_allow_message(){
    AnodeAllowMessages = NewSet[mqttp.Topic]()
    BnodeAllowMessages = NewSet[mqttp.Topic]()
    // for ANode 
    AnodeAllowMessages.Add(xnode.ROUTE_MESSAGE)
    AnodeAllowMessages.Add(xnode.CLEAR_SESSION)
    AnodeAllowMessages.Add(xnode.CHECK_SESSION)
    AnodeAllowMessages.Add(xnode.CHECK_SESSION_ECHO)
    AnodeAllowMessages.Add(xnode.DELIVERY_SHARE_MESSAGE)
    AnodeAllowMessages.Add(xnode.FETCH_RETAIN_MESSAGE)
    AnodeAllowMessages.Add(xnode.RETAIN_MESSAGE_ECHO)
    AnodeAllowMessages.Add(xnode.INC_APPREF)
    AnodeAllowMessages.Add(xnode.FETCH_SHARE_MESSAGE)
    AnodeAllowMessages.Add(xnode.FETCH_APPREF)
    AnodeAllowMessages.Add(xnode.FETCH_METRICS)
    AnodeAllowMessages.Add(xnode.CHECK_SESSION_COMPLETE)

    // for BNode
    BnodeAllowMessages.Add(xnode.ROUTE_MESSAGE)
    BnodeAllowMessages.Add(xnode.CLEAR_SESSION)
    BnodeAllowMessages.Add(xnode.CHECK_SESSION)
    BnodeAllowMessages.Add(xnode.CHECK_SESSION_ECHO)
    BnodeAllowMessages.Add(xnode.FETCH_APPREF_ECHO)
    BnodeAllowMessages.Add(xnode.FETCH_RETAIN_MESSAGE)
    BnodeAllowMessages.Add(xnode.RETAIN_MESSAGE_ECHO)
    BnodeAllowMessages.Add(xnode.INC_APPREF)
    BnodeAllowMessages.Add(xnode.DEC_APPREF)
    BnodeAllowMessages.Add(xnode.FETCH_SHARE_MESSAGE_ECHO)
    BnodeAllowMessages.Add(xnode.FETCH_METRICS_ECHO)
}

func init(){
	lic, err := licenses.LicenseVerify()
    if err != nil {
        slog.Error(fmt.Sprintf("LicenseVerify error: %v", err))
    }
    FreeMQTTDB = &MemDB{
        apps:    make(map[AppID]*MQTTApp),
        nodeid:  "A0",
        license: lic,
        start_at: time.Now().Unix(),
    }
//  logger.NodeID = FreeMQTTDB.nodeid
    init_allow_message()
}

func (db *MemDB) GetApp(appid AppID) *MQTTApp {
    db.mu.Lock()
    defer db.mu.Unlock()
	if v, ok := db.apps[appid]; ok {
		return v
	}
    new_app := &MQTTApp{
        appid: appid,
         // sessions daabase
        ssdb: map[mqttp.ClientID]*Session{},
        // no share subscription database
        subdb: map[mqttp.TopicFilter]Set[mqttp.ClientID]{},
        // share subscription database
        sharedb: map[mqttp.ShareName]map[mqttp.TopicFilter]Set[mqttp.ClientID]{},
        // Topic filter matched topics of retain message
        tf_retain_topics: map[mqttp.TopicFilter]Set[mqttp.Topic]{},
        // retain message
        retain_msg: map[mqttp.Topic]*mqttp.Publish{},
        // wait to delivery share sub messages
        share2messages: map[uuid.UUID]*mqttp.Publish{}, 
    }
    db.apps[appid] = new_app
    return new_app
}

func (db *MemDB) ContainsApp(appid AppID) bool {
    db.mu.RLock()
    defer db.mu.RUnlock()
	_, ok := db.apps[appid]
    return ok
}
