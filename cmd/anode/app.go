package main
import (
    "fmt"
	"io"
    "sync"
	"time"
	"uuid"
	"bytes"
    "strconv"
    "strings"
    "log/slog"
	"encoding/json/v2"
  	"math/rand/v2"
	"gomqtt/mqttp"
	"gomqtt/xnode"
    "github.com/huandu/go-clone"
//	"github.com/ugorji/go/codec"
)

type Metrics struct {
    NodeID string               `json:"nodeid"`
    AppID string                `json:"appid"`
    ClientCount int             `json:"client_count"`
    ReceivedMessageCount int    `json:"received_message_count"`
    SendMessageCount int        `json:"send_message_count"`
    RetainMessageCount int      `json:"retain_message_count"`
    SubCount int                `json:"sub_count"`
    ShareSubCount int           `json:"share_sub_count"`
    Timestamps int64            `json:"timestamps"`
}

type BMetrics struct {
    NodeID string
    BNodeCount int
    AppCount int
    ClientCount int
    ReceivedMessageCount int
    SendMessageCount int
    RetainMessageCount int
    NormalSubCount int
    ShareSubCount int
    Uptime int
    Timestamps int
}

type MQTTApp struct {
	appid AppID
    sei int  // session expire interval

	received_message_count int
    sent_message_count int
    normal_sub_count int
    share_sub_count int
    retain_message_count int

    inflight_out_count int
    inflight_in_count int

	// sessions daabase
	ssdb map[mqttp.ClientID]*Session 

    // no share subscription database
    subdb map[mqttp.TopicFilter]Set[mqttp.ClientID] 

    // share subscription database
    sharedb map[mqttp.ShareName]map[mqttp.TopicFilter]Set[mqttp.ClientID]

    // Topic filter matched topics of retain message
    tf_retain_topics map[mqttp.TopicFilter]Set[mqttp.Topic]

    // retain message
    retain_msg map[mqttp.Topic]*mqttp.Publish

    // wait to delivery share sub messages
    share2messages map[uuid.UUID]*mqttp.Publish

    // read & writer lock
    mu sync.RWMutex
}

func (app *MQTTApp) IncReceivedMsgCount(needlock bool) {
    if needlock {
        app.mu.Lock()
        defer app.mu.Unlock()
    }
    app.received_message_count += 1
}

func (app *MQTTApp) IncSentMsgCount(needlock bool) {
    if needlock {
        app.mu.Lock()
        defer app.mu.Unlock()
    }
    app.sent_message_count += 1
}

func (app *MQTTApp) IncShareSubCount(needlock bool) {
    if needlock {
        app.mu.Lock()
        defer app.mu.Unlock()
    }
    app.share_sub_count += 1
}

func (app *MQTTApp) IncNormalSubCount(needlock bool) {
    if needlock {
        app.mu.Lock()
        defer app.mu.Unlock()
    }
    app.normal_sub_count += 1
}

func (app *MQTTApp) IncRetainMsgCount(needlock bool) {
    if needlock {
        app.mu.Lock()
        defer app.mu.Unlock()
    }
    app.retain_message_count += 1
}

func (app *MQTTApp) SessionPresent(clientid mqttp.ClientID, needlock bool) bool {
    if needlock {
        app.mu.RLock()
        defer app.mu.RUnlock()
    }
	_, ok := app.ssdb[clientid]
	return ok
}

func (app *MQTTApp) SessionCount(needlock bool) int {
    if needlock {
        app.mu.RLock()
        defer app.mu.RUnlock()
    }
	return len(app.ssdb)
}

func (app *MQTTApp) GetSession(clientid mqttp.ClientID, needlock bool) *Session {
    if needlock {
        app.mu.RLock()
        defer app.mu.RUnlock()
    }
	v, ok := app.ssdb[clientid]
    if ok {
        return v
    }
	return nil
}

func (app *MQTTApp) AddSession(s *Session) {
    app.mu.Lock()
    defer app.mu.Unlock()      
	if v, ok := app.ssdb[s.clientid]; ok{
        v.Clear()
        delete(app.ssdb, s.clientid)
    } 
    app.ssdb[s.clientid] = s
    return 
}
func (app *MQTTApp) RemoveSession(clientid mqttp.ClientID) {
    app.mu.Lock()
    defer app.mu.Unlock()        
    if v, ok := app.ssdb[clientid]; ok {
        for tf, _ := range v.subdb {
            app.RemoveSub(tf, clientid)
        }
        v.Clear()
    }
    delete(app.ssdb, clientid)
}

func (app *MQTTApp) AddSub(item *mqttp.SubItem, clientid mqttp.ClientID) {
    var share_group map[mqttp.TopicFilter]Set[mqttp.ClientID]
    var cset Set[mqttp.ClientID]
    tf := item.TF()
    app.mu.Lock()
    defer app.mu.Unlock()      
    s := app.GetSession(clientid, false)
    s.subdb[tf] = item
    if item.GetShared() {
        elist := strings.Split(tf, "/")
        share_name := elist[1]
        tf2 := strings.Join(elist[1:], "/")
    	if v, ok := app.sharedb[share_name]; ok {
            share_group = v
        } else {
            share_group = make(map[mqttp.TopicFilter]Set[mqttp.ClientID])
        }
        if v, ok := share_group[tf2]; ok {
            cset = v
        } else {
            cset = NewSet[mqttp.ClientID]()
            share_group[tf2] = cset
        }
        if cset.Contains(clientid) {
            item.SetExist(true)
        } else {
            item.SetExist(false)
            cset.Add(clientid)
        }
    } else {
        if v, ok := app.subdb[tf]; ok {
            cset = v
        } else {
            cset = NewSet[mqttp.ClientID]()
            app.subdb[tf] = cset
        }
        if cset.Contains(clientid) {
            item.SetExist(true)
        } else {
            item.SetExist(false)
            cset.Add(clientid)
        }
    }
}

func (app *MQTTApp) RemoveSub(tf mqttp.TopicFilter, clientid mqttp.ClientID) {
    app.mu.Lock()
    defer app.mu.Unlock()      
    s := app.GetSession(clientid, false)
    if s == nil {
        slog.Error(fmt.Sprintf("Invalid clienid(%s) aid(%s)", clientid,app.appid))
        return
    }
    delete(s.subdb, tf)
	if mqttp.SharedTopicRegexp.MatchString(tf) {
        elist := strings.Split(tf, "/")
        share_name := elist[1]
        tf2 := strings.Join(elist[1:], "/")
    	if share_group, ok := app.sharedb[share_name]; ok {
            if v, ok := share_group[tf2]; ok {
                v.Remove(clientid)
            }
        } 
    } else {
        if v, ok := app.subdb[tf]; ok {
            v.Remove(clientid)
        }
    }
}

func (app *MQTTApp) Dispatch(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    var appid, snodeid, clientid, upstreamid, ssubopt, ssubid string
    var ok bool
    slog.Debug(fmt.Sprintf("Dispatch aid(%s)", app.appid))
    if app.appid == BridgeAppID {
        slog.Debug(fmt.Sprintf("dispach topic(%s) from BNode(%s)", p.GetTopic(), p.GetFromId()))
        ppdict := p.GetUserPropertyMap()
        if appid, ok = ppdict["appid"]; !ok { return} 
        if snodeid, ok = ppdict["snodeid"]; !ok { return} 
        if clientid, ok = ppdict["clientid"]; !ok { return} 
        if upstreamid, ok = ppdict["upstreamid"]; !ok { return} 
        if ssubopt, ok = ppdict["suboption"]; !ok { return} 
        if ssubid, ok = ppdict["subid"]; !ok { return} 

        if !FreeMQTTDB.ContainsApp(appid) {
            slog.Error(fmt.Sprintf("Invalid aid(%s)from upstream", appid))
            return
        }
        if len(upstreamid) == 0 {
            slog.Error(fmt.Sprintf("Invalid upstreamid(%s)", upstreamid))
            return
        }
        topic := p.GetTopic()
        if !AnodeAllowMessages.Contains(topic) {
            slog.Error(fmt.Sprintf("Invalid pakcet topic(%s) from upstream(%s)", topic, upstreamid))
            return
        }
        
        owner_app := FreeMQTTDB.GetApp(appid)
        switch topic {
            case xnode.CLEAR_SESSION:
                owner_app.KickOut(clientid)
            case xnode.CHECK_SESSION:
                owner_app.CheckSessionPresentLocal(snodeid, clientid, upstreamid)
                owner_app.KickOut(clientid)
            case xnode.CHECK_SESSION_ECHO:
                owner_app.RestoreSessionLocal(clientid, p)
            case xnode.CHECK_SESSION_COMPLETE:
                owner_app.RestoreSessionLocal(clientid, p)
                session := owner_app.GetSession(clientid, true)
                if session.state == CONNECTING {
                    flags := byte(0x01)
                    if session.new {
                        flags = 0x00
                    }
                    session.send_connack(flags, mqttp.CodeSuccess)
                } else {
                    slog.Error(fmt.Sprintf("Invalid session state: %02X", session.state))
                }
            case xnode.ROUTE_MESSAGE:
                app.DispatchDownstream(p, initiatorID)
            case xnode.FETCH_RETAIN_MESSAGE:
                owner_app.RetainMessageEcho(snodeid, clientid, p)
            case xnode.RETAIN_MESSAGE_ECHO:
                i, err := strconv.Atoi(ssubopt)
                options := uint8(0)
                if err == nil {
                    options = uint8(i)
                }
                subid := mqttp.MQTT_vuint32(0)
                id, err := strconv.Atoi(ssubid)
                if err == nil {
                    subid = mqttp.MQTT_vuint32(id)
                }
                subitem := &mqttp.SubItem{Options:options, Subid:subid}
                owner_app.DeliveryRetainMessage(p, subitem, clientid)
            case xnode.FETCH_SHARE_MESSAGE:
                app.FetchShareMessage(p, appid, upstreamid, initiatorID)
            case xnode.DELIVERY_SHARE_MESSAGE:
                owner_app.DeliveryShareMessage(p, initiatorID)
            case xnode.FETCH_APPREF:
                app.FetchAppRefEcho(upstreamid)
            case xnode.FETCH_METRICS:
                pv := p.GetProperty(mqttp.Correlation_Data)
                var correlation_data []byte
                if pv == nil {
                    // pass
                } else {
                    correlation_data = pv.([]byte)
                    app.FetchMetricsEcho(upstreamid, correlation_data)
                } 
        }

    } else {
        bnode_app := FreeMQTTDB.GetApp(BridgeAppID)
        // delivery local
        app.DispatchLocal(p, initiatorID)
        if len(bnode_app.ssdb) == 0 && CONF.Properties.SharedSubscriptionAvailable {
            app.DispatchShareSubLocal(p, initiatorID)
        } else {
            // delivery to upstream
            app.DeliveryUpstream(p, initiatorID)
        }
    }
}

func (app *MQTTApp) DispatchLocal(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    var s *Session
    app.mu.RLock()
    defer app.mu.RUnlock()      
    topic := p.GetTopic()
    tflist := mqttp.GetTFListBacktrack(topic)
    // for not shared subscription
    for i, tf := range tflist {
        if cset, ok := app.subdb[tf]; ok {
            for clientid, _ := range cset {
                s = app.GetSession(clientid, false)
                if s != nil && s.state == CONNECTED {
                    if subitem, ok := s.subdb[tf]; ok {
                        slog.Debug(fmt.Sprintf("dispatch: tf(%s) index(%d) cid(%s)", tf, i, clientid))
                        cloned := clone.Clone(p).(*mqttp.Publish)
                        s.delivery2(cloned, subitem, initiatorID)
                    }
                }
            }
        }
    }
}

func (app *MQTTApp) StripOff(p *mqttp.Publish) *mqttp.Publish {
	r := bytes.NewBuffer(p.GetPayload())
    // first byte of fixed head
	b, err := mqttp.ReadByte(r)
    //  flags := b & 0x0F
    pktype := mqttp.PKType(b >> 4)
    if pktype != mqttp.PUBLISH {
        slog.Error(fmt.Sprintf("Invalid packet type(%d)", pktype))
        return nil
    }
    // read remaining length
	remLen, err := mqttp.ReadUvarint(r)
	if err != nil {
		slog.Error(fmt.Sprintf("reading remianing len error: %v",err.Error()))
		return nil
	}
    // read remining data
	rdata := make([]byte, int(remLen))
	n, err := io.ReadFull(r, rdata)
	if err != nil {
		slog.Error(err.Error())
		return nil
	}
	if n != int(remLen) {
		slog.Error(fmt.Sprintf("failed to read remained data. remain_len:%d n:%d", remLen, n))
		return nil
	}
    pkt := mqttp.NewPublish(mqttp.MQTT50)
	err = pkt.Unpack(rdata)
    if err == nil {
        return pkt
    } 
	return nil
}

func (app *MQTTApp) DeliveryRetainMessage(p *mqttp.Publish, subitem *mqttp.SubItem, clientid mqttp.ClientID) {
    slog.Debug(fmt.Sprintf("delivery retain message to appid:%s clientid:%s", app.appid, clientid))
    dw_p := app.StripOff(p)
    s := app.GetSession(clientid, true)
    if dw_p == nil {
        slog.Error("Invalid publish packet")
        return 
    }
    if s == nil {
        slog.Error(fmt.Sprintf("Invalid cid(%s)", clientid))
        return
    }
    s.delivery2(dw_p, subitem, clientid)
}

func (app *MQTTApp) RandomUpstreamID(needlock bool) mqttp.ClientID {
    if needlock {
        app.mu.RLock()
        defer app.mu.RUnlock()      
    }
    if len(app.ssdb) == 0 {
        return ""
    }
    keys := make([]mqttp.ClientID, 0, len(app.ssdb))
    for k := range app.ssdb {
        keys = append(keys, k)
    }
    i := rand.IntN(len(keys))
    return keys[i]
}

func (app *MQTTApp) ShareRandomClientID(sn string, tf string, needlock bool) mqttp.ClientID {
    if needlock {
        app.mu.RLock()
        defer app.mu.RUnlock()      
    }
    if tf2clients, ok := app.sharedb[sn]; ok {
        if cset, ok := tf2clients[tf]; ok {
            if len(cset) == 0 {
                return ""
            }
            keys := make([]mqttp.ClientID, 0, len(cset))
            for k := range cset {
                keys = append(keys, k)
            }
            i := rand.IntN(len(keys))
            return keys[i]
        }
    }
    return ""
}

func (app *MQTTApp) DeliveryUpstream(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    nodeid := FreeMQTTDB.nodeid
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    topic := p.GetTopic()
    slog.Debug(fmt.Sprintf("delivery_upstream topic(%s) to nodeid(%s) version(%d)", topic, nodeid, p.GetVersion()))
    upstreamid := bapp.RandomUpstreamID(true)
    if len(upstreamid) == 0 {
        return
    }
    s := bapp.GetSession(upstreamid,true)
    //p.SetVersion(mqttp.MQTT50)
    up := mqttp.NewPublish(mqttp.MQTT50)
    subitem := mqttp.NewSubItem(0x01)
    payload := mqttp.PackFullPacket(p)
    up.SetTopic(xnode.ROUTE_MESSAGE)
    up.SetQoS(0x01)
    up.SetPayload(payload)
   	up.SetExpiredAt(time.Now().Unix() + 60)
    up.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
    if topic[0] != '$' && CONF.Properties.SharedSubscriptionAvailable {
        uuid := uuid.NewV7()
        correlation_data := uuid[:]
        up.SetProperty(mqttp.Correlation_Data, correlation_data)
    }
    s.delivery2(up, subitem, initiatorID)
    slog.Debug(fmt.Sprintf("delivery to: %s initiator: %s", upstreamid, initiatorID))
}

func (app *MQTTApp) BroadcastUpstream(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    nodeid := FreeMQTTDB.nodeid
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    topic := p.GetTopic()
    slog.Debug(fmt.Sprintf("broadcast_upstream topic(%s) to nodeid(%s) ver(%d)", topic, nodeid, p.GetVersion()))
    bapp.mu.RLock()
    defer bapp.mu.RUnlock()
    if bapp.SessionCount(false) == 0 {
        slog.Debug(fmt.Sprintf("no B-Node"))
        return
    }
    for k, s := range bapp.ssdb {
        up := clone.Clone(p).(*mqttp.Publish)
        up.SetVersion(mqttp.MQTT50)
        subitem := mqttp.NewSubItem(0x01)
        up.SetQoS(0x01)
       	up.SetExpiredAt(time.Now().Unix() + 60)
        up.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
        s.delivery2(up, subitem, initiatorID)
        slog.Debug(fmt.Sprintf("broadcast to: %s", k))
    }
}

func (app *MQTTApp) FetchShareMessage(p *mqttp.Publish, appid AppID, upstreamid mqttp.ClientID, initiatorID mqttp.ClientID) {
    slog.Debug(fmt.Sprintf("enter fetch_share_message aid(%s) upstreamid(%s)", app.appid, upstreamid))
    correlation_data := p.GetProperty(mqttp.Correlation_Data).([]byte)
    uuid_key := uuid.UUID([16]byte(correlation_data))
    owner_app := FreeMQTTDB.GetApp(appid)
    owner_app.mu.RLock()
  //defer owner_app.mu.RUnlock()
  // 
    if p2, ok := owner_app.share2messages[uuid_key]; ok {
        topic := p2.GetTopic()
        if topic[0]=='/' {
            topic = topic[1:]
        }
        tflist := mqttp.GetTFListBacktrack(topic)
        shareTF2client := make(map[mqttp.TopicFilter]mqttp.ClientID, len(tflist))
        for sharename := range owner_app.sharedb {
            for _, tf := range tflist {
                clientid := owner_app.ShareRandomClientID(sharename, tf, false)
                if s := owner_app.GetSession(clientid, false); s != nil && s.state==CONNECTED {
                    full_tf := "$share/" + sharename + "/" + tf
                    shareTF2client[full_tf] = clientid
                }
            }
        }
        up := mqttp.NewPublish(mqttp.MQTT50)
        subitem := mqttp.NewSubItem(0x01)
        up.SetTopic(xnode.FETCH_SHARE_MESSAGE_ECHO)
        up.SetQoS(0x01)
        payload := mqttp.CodecEncode(shareTF2client)
        up.SetPayload(payload)
        up.SetExpiredAt(time.Now().Unix() + 60)
        up.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
        up.SetProperty(mqttp.Correlation_Data, correlation_data)
        owner_app.mu.RUnlock()
        up_session := app.GetSession(upstreamid, true)
        up_session.delivery2(up, subitem, initiatorID)
        slog.Debug(fmt.Sprintf("fetch share message echo to: %s", upstreamid))
    } else {
        slog.Error("invalid correlation_data")
        owner_app.mu.RUnlock()
        return
    }
}

func (app *MQTTApp) DispatchShareSubLocal(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    topic := p.GetTopic()
    if topic[0] == '/' {
        topic = topic[1:]
    }
    tflist := mqttp.GetTFListBacktrack(topic)
    app.mu.RLock()
    defer app.mu.RUnlock()
    for _, tf := range tflist {
        for sharename := range app.sharedb {
            clientid := app.ShareRandomClientID(sharename, tf, false)
            if s := app.GetSession(clientid, false); s != nil && s.state==CONNECTED {
                full_tf := "$share/" + sharename + "/" + tf
                if subitem, ok := s.subdb[full_tf]; ok {
                    slog.Debug(fmt.Sprintf("shared dispatch tf(%s) cid(%s)", full_tf, clientid))
                    cloned := clone.Clone(p).(*mqttp.Publish)
                    s.delivery2(cloned, subitem, initiatorID)
                } else {
                    slog.Error(fmt.Sprintf("no subscription tf(%s) for cid(%s)", full_tf, clientid))
                }
            }
        }
    }
}

func (app *MQTTApp) DeliveryShareMessage(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    app.mu.Lock()
    defer app.mu.Unlock()
    slog.Debug(fmt.Sprintf("enter delivery_share_message aid(%s)", app.appid))
    correlation_data := p.GetProperty(mqttp.Correlation_Data).([]byte)
    uuid_key := uuid.UUID([16]byte(correlation_data))
    if dwp, ok := app.share2messages[uuid_key]; ok {
        shareTF2client := make(map[mqttp.TopicFilter]mqttp.ClientID)
        if err := mqttp.CodecDecode(p.GetPayload(), &shareTF2client); err != nil {
            for tf, clientid := range shareTF2client {
                if s := app.GetSession(clientid, false); s != nil {
                    if subitem, ok := s.subdb[tf]; ok {
                        slog.Debug(fmt.Sprintf("tf(%s), suboption(%02x) cid(%s)", tf, subitem.Options, clientid))
                        cloned := clone.Clone(dwp).(*mqttp.Publish)
                        s.delivery2(cloned, subitem, initiatorID)
                    }
                }
            }
        } else {
            slog.Error(fmt.Sprintf("mqttp.CodecDecode error: %v", err))
        }
        delete(app.share2messages, uuid_key)
    } else {
        slog.Error("invalid correlation_data")
    }
}

func (app *MQTTApp) DispatchDownstream(p *mqttp.Publish, initiatorID mqttp.ClientID) {
    slog.Debug(fmt.Sprintf("dispatch downstream topic(%s) aid(%s)", p.GetTopic(), app.appid))
    correlation_data := p.GetProperty(mqttp.Correlation_Data).([]byte)
    uuid_key := uuid.UUID([16]byte(correlation_data))
    ppdict := p.GetUserPropertyMap()
    if appid, ok := ppdict["appid"]; ok { 
        dwp := app.StripOff(p)
        // dispatch local
        owner_app := FreeMQTTDB.GetApp(appid)
        if len(correlation_data) == 16 {
            owner_app.share2messages[uuid_key] = dwp
            slog.Debug(fmt.Sprintf("uuid_key:%", uuid_key))
        }
        owner_app.DispatchLocal(dwp, initiatorID)
    }
}

func (app *MQTTApp) DispatchRetainMessage(p *mqttp.Subscribe, clientid mqttp.ClientID) {
    app.mu.Lock()
    defer app.mu.Unlock()
    session := app.GetSession(clientid, false)
    if session == nil {
        return
    }
    for i, item := range p.SubItemList {
        if item.GetShared() || item.RH() == 2 || item.GetValid() == false {
            slog.Debug(fmt.Sprintf("item(%d) shared(%b) RH(%d) Valid(%b)", i, item.GetShared(),item.RH(), item.GetValid()))
            continue
        }
        if item.GetExist() && item.RH()==1 {
            slog.Debug(fmt.Sprintf("exist(%v) RH(%d)", item.GetExist(), item.RH()))
            continue
        }
        if tset, ok := app.tf_retain_topics[item.TF()]; ok {
            for topic := range tset {
                slog.Debug(fmt.Sprintf("topic: %s", topic))
                if msg, ok := app.retain_msg[topic]; ok {
                    if msg.Expired() {
                        delete(app.retain_msg, topic)
                        slog.Debug(fmt.Sprintf("topic(%s) q(%d) expired", topic, msg.GetQoS()))
                    } else {
                        cloned := clone.Clone(msg).(*mqttp.Publish)
                        session.delivery2(cloned, item, clientid)

                    }
                }
            }
        }
    }    
}

func (app *MQTTApp) StoreRetainMsg(p *mqttp.Publish) {
    app.mu.Lock()
    defer app.mu.Unlock()
    topic := p.GetTopic()
    app.retain_msg[topic] = p
    tflist := mqttp.GetTFListBacktrack(topic)
    for _, tf := range tflist {
        if tpset, ok := app.tf_retain_topics[tf]; ok{
            tpset.Add(topic)
        } else {
            new_set := NewSet[mqttp.Topic]()
            new_set.Add(topic)
            app.tf_retain_topics[tf] = new_set
        }
    }
}

func (app *MQTTApp) RemoveRetainMsg(p *mqttp.Publish) {
    app.mu.Lock()
    defer app.mu.Unlock()
    topic := p.GetTopic()
    delete(app.retain_msg, topic)
    tflist := mqttp.GetTFListBacktrack(topic)
    for _, tf := range tflist {
        if tpset, ok := app.tf_retain_topics[tf]; ok{
            tpset.Remove(topic)
        } 
    }
}

func (app *MQTTApp) PublishSystemInfo(initiatorID mqttp.ClientID) {
    nodeid := FreeMQTTDB.nodeid
    metrics := Metrics{
        NodeID: nodeid,
        AppID: app.appid,
        ClientCount: len(app.ssdb),
        ReceivedMessageCount: app.received_message_count,
        SendMessageCount: app.sent_message_count,
        RetainMessageCount: app.retain_message_count,
        SubCount: app.normal_sub_count,
        ShareSubCount: app.share_sub_count,
        Timestamps: time.Now().Unix(),
    }

    payload, err := json.Marshal(metrics)
    if err != nil {
        slog.Error(fmt.Sprintf("json.Marshal error: %v", err))
        return
    }
    p := mqttp.NewPublish(mqttp.MQTT50)
    p.SetTopic("$SYS/METRICS")
    p.SetQoS(0)
    p.SetPayload(payload)
   	p.SetExpiredAt(time.Now().Unix() + int64(CONF.Properties.MessageExpiryInterval))
    app.Dispatch(p, initiatorID)
}

// async def clear_session_of_other_node(self, clientid: ClientID)
func (app *MQTTApp) ClearSessionFromOtherNode(clientid mqttp.ClientID) {
    if app.appid == BridgeAppID {
        return
    }
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    bapp.mu.RLock()
    defer bapp.mu.RUnlock()
    if len(bapp.ssdb) == 0 {
        return
    }
    upstreamid := bapp.RandomUpstreamID(false)
    session := bapp.GetSession(upstreamid, false)
    p := mqttp.NewPublish(mqttp.MQTT50)
    p.SetTopic(xnode.CLEAR_SESSION)
    p.SetQoS(1)
    p.SetPayload([]byte{})
   	p.SetExpiredAt(time.Now().Unix() + 60)
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("clientid", clientid))
    subitem := mqttp.NewSubItem(0x01)
    session.delivery2(p, subitem, clientid)
    slog.Debug(fmt.Sprintf("issue clear session to upstream(%s)", upstreamid))
}

// async def check_session_of_other_node(self, clientid: ClientID)
func (app *MQTTApp) CheckSessionFromOtherNode(clientid mqttp.ClientID) {
    if app.appid == BridgeAppID {
        return
    }
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    bapp.mu.RLock()
    defer bapp.mu.RUnlock()
    if len(bapp.ssdb) == 0 {
        return
    }
    upstreamid := bapp.RandomUpstreamID(false)
    session := bapp.GetSession(upstreamid, false)
    p := mqttp.NewPublish(mqttp.MQTT50)
    p.SetTopic(xnode.CHECK_SESSION)
    p.SetQoS(1)
    p.SetPayload([]byte{})
   	p.SetExpiredAt(time.Now().Unix() + 60)
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("clientid", clientid))
    subitem := mqttp.NewSubItem(0x01)
    session.delivery2(p, subitem, clientid)
    slog.Debug(fmt.Sprintf("issue check session to upstream(%s)", upstreamid))
}

func (app *MQTTApp) CheckSessionPresentLocal(snodeid NodeID, clientid mqttp.ClientID, upstreamid mqttp.ClientID) {
    slog.Debug(fmt.Sprintf("enter check session: aid(%s) snodeid(%s) upstreamid(%s) cid(%s)", app.appid, snodeid, upstreamid, clientid))
    p := mqttp.NewPublish(mqttp.MQTT50)
    p.SetTopic(xnode.CHECK_SESSION_ECHO)
    p.SetQoS(1)
    p.SetPayload([]byte{})
   	p.SetExpiredAt(time.Now().Unix() + 60)
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("dnodeid", snodeid))
    p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("clientid", clientid))
    app.mu.RLock()
    if app.SessionPresent(clientid, false) {
        s := app.GetSession(clientid, false)
        p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("present", "1"))
        ctx := s.context_packle()
        p.SetPayload(ctx)
        slog.Debug(fmt.Sprintf("sessionPresent cid(%s)", clientid))
    } else {
        p.SetPayload([]byte{})
    } 
    app.mu.RUnlock()
    
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    session := bapp.GetSession(upstreamid, true)
    subitem := mqttp.NewSubItem(0x01)
    session.delivery2(p, subitem, clientid)
    slog.Debug(fmt.Sprintf("check session echo to upstream(%s)", upstreamid))
}

func (app *MQTTApp) RestoreSessionLocal(clientid mqttp.ClientID, p *mqttp.Publish) {
    s := app.GetSession(clientid, true)
    if s == nil {
        return
    }
    s.new = false
    ctx := &SessionCtx{}
    if err := mqttp.CodecDecode(p.GetPayload(), ctx); err != nil {
        slog.Error(fmt.Sprintf(" mqttp.CodecDecode error: %v", err))
    }
    s.curr_pid = ctx.CuurPid
    s.subdb = ctx.Subdb
    for k, v := range ctx.Incoming {
        p := mqttp.UnpackFullPacket(v.Pickle)
        if p == nil {
            continue
        }
        if pub, ok := p.(*mqttp.Publish); ok {
            s.incoming_inflight[k] = &FlyingMsg{Pub:pub, NextPKType:v.NextPKType}
        } else {
            slog.Error(fmt.Sprintf("Assert p.(*Publish) error"))
        }
    }
    for k, v := range ctx.Outgoing {
        p := mqttp.UnpackFullPacket(v.Pickle)
        if p == nil {
            continue
        }
        if pub, ok := p.(*mqttp.Publish); ok {
            s.outgoing_inflight[k] = &FlyingMsg{Pub:pub, NextPKType:v.NextPKType}
        } else {
            slog.Error(fmt.Sprintf("Assert p.(*Publish) error"))
        }
    }
}

func (app *MQTTApp) KickOut(clientid mqttp.ClientID) {
    s := app.GetSession(clientid, true)
    if s == nil {
        return
    }
    if s.state == CONNECTED {
        s.state = KICKOUT
        s.send_disconnect(mqttp.CodeSessionTakenOver)
        s.Close()
    }
    app.RemoveSession(clientid)
}

func (app *MQTTApp) FetchRetainMessageFromOtherNodes(p *mqttp.Subscribe, clientid mqttp.ClientID) {
    if app.appid == BridgeAppID {
        return
    }
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    bapp.mu.RLock()
    defer bapp.mu.RUnlock()
    if len(bapp.ssdb) == 0 {
        return
    }

    upstreamid := bapp.RandomUpstreamID(false)
    s := bapp.GetSession(upstreamid, false)

    subitems_pickle := mqttp.CodecEncode(p.SubItemList)
    p2 := mqttp.NewPublish(mqttp.MQTT50)
    p2.SetTopic(xnode.FETCH_RETAIN_MESSAGE)
    p2.SetQoS(1)
    p2.SetPayload(subitems_pickle)
   	p2.SetExpiredAt(time.Now().Unix() + 60)
    p2.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
    p2.SetProperty(mqttp.User_Property, mqttp.NewStringPair("clientid", clientid))
    subitem := mqttp.NewSubItem(0x01)
    s.delivery2(p2, subitem, clientid)
    slog.Debug(fmt.Sprintf("fetch reatain messages cmd be deliveried to upstreamid(%s)", upstreamid))
}

func (app *MQTTApp) RetainMessageEcho(snodeid NodeID, clientid mqttp.ClientID, p *mqttp.Publish) {
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    if len(bapp.ssdb) == 0 {
        return
    }
    subitem_list := make([]*mqttp.SubItem, 0)
    if err := mqttp.CodecDecode(p.GetPayload(), &subitem_list); err != nil {
        slog.Error(fmt.Sprintf("mqttp.CodecDecode error: %v", err))
        return
    }

    upstreamid := bapp.RandomUpstreamID(true)
    s := bapp.GetSession(upstreamid, true)

    app.mu.Lock()
    defer app.mu.Unlock()

    for _, item := range subitem_list {
        if item.GetShared() || item.RH()==2 || item.GetValid()==false {
            slog.Error(fmt.Sprintf("shared(%v) RH(%02x) valid(%v)", item.GetShared(), item.RH(), item.GetValid()))
            continue
        }
        if item.GetExist() && item.RH()==1 {
            slog.Error(fmt.Sprintf("exist(%v) RH(%02x)", item.GetExist(), item.RH()))
            continue
        }
        if topic_set, ok := app.tf_retain_topics[item.TF()]; ok{
            for topic := range topic_set {
                slog.Debug(fmt.Sprintf("topic: %s", topic))
                if msg, ok := app.retain_msg[topic]; ok {
                    if msg.Expired() {
                        slog.Warn(fmt.Sprintf("topic(%s) q(%d) expired", msg.GetTopic(), msg.GetQoS()))
                        app.RemoveRetainMsg(msg)                        
                        continue
                    }
                //  cloned := clone.Clone(msg).(*mqttp.Publish)
                    payload := mqttp.PackFullPacket(msg)
                    echo_p := mqttp.NewPublish(mqttp.MQTT50)
                    echo_p.SetTopic(xnode.RETAIN_MESSAGE_ECHO)
                    echo_p.SetQoS(1)
                    echo_p.SetPayload(payload)
                    echo_p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("appid", app.appid))
                    echo_p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("dnodeid", snodeid))
                    echo_p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("clientid", clientid))
                    echo_p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("suboption", strconv.Itoa(int(item.Options))))
                    if item.GetSubID() > 0 {
                        echo_p.SetProperty(mqttp.User_Property, mqttp.NewStringPair("subid", strconv.Itoa(int(item.GetSubID()))))
                    }
                    subitem := mqttp.NewSubItem(0x01)
                    s.delivery2(echo_p, subitem, clientid)
                }
            }
        }
    }
}

func (app *MQTTApp) FetchAppRefEcho(upstreamid mqttp.ClientID) {
    // must be coming from bnode
    if app.appid != BridgeAppID {
        return 
    }
    appref_map := make(map[AppID]int, 0)
    for k, v := range FreeMQTTDB.apps {
        if k != BridgeAppID {
            appref_map[k] = len(v.ssdb)
        }
    }
    payload := mqttp.CodecEncode(appref_map)

    echo_p := mqttp.NewPublish(mqttp.MQTT50)
    echo_p.SetTopic(xnode.FETCH_APPREF_ECHO)
    echo_p.SetQoS(1)
    echo_p.SetPayload(payload)
   	echo_p.SetExpiredAt(time.Now().Unix() + 120)
    subitem := mqttp.NewSubItem(0x01)
    s := app.GetSession(upstreamid, true)
    s.delivery2(echo_p, subitem, upstreamid)
}

func (app *MQTTApp) FetchMetricsEcho(upstreamid mqttp.ClientID, correlation_data []byte) {
    received_message_count := 0
    sent_message_count := 0
    retain_message_count := 0
    normal_sub_count := 0
    share_sub_count := 0
    for _, v := range FreeMQTTDB.apps {
        received_message_count += v.received_message_count
        sent_message_count += v.sent_message_count
        retain_message_count += len(v.retain_msg)
        normal_sub_count += len(v.subdb)
        share_sub_count += len(v.sharedb)
    }
    bapp := FreeMQTTDB.GetApp(BridgeAppID)
    metrics := &BMetrics {
        NodeID: FreeMQTTDB.nodeid,
        BNodeCount: len(bapp.ssdb),
        AppCount: len(FreeMQTTDB.apps),
        ClientCount: FreeMQTTDB.conn_num,
        ReceivedMessageCount: received_message_count,
        SendMessageCount: sent_message_count,
        RetainMessageCount: retain_message_count,
        NormalSubCount: normal_sub_count,
        ShareSubCount: share_sub_count,
        Uptime: int(time.Now().Unix()-FreeMQTTDB.start_at),
        Timestamps: int(time.Now().Unix()),
    }
    payload := mqttp.CodecEncode(metrics)
    echo_p := mqttp.NewPublish(mqttp.MQTT50)
    echo_p.SetTopic(xnode.FETCH_METRICS_ECHO)
    echo_p.SetQoS(1)
    echo_p.SetPayload(payload)
   	echo_p.SetExpiredAt(time.Now().Unix() + 120)
    echo_p.SetProperty(mqttp.Correlation_Data, correlation_data)
    subitem := mqttp.NewSubItem(0x01)
    s := app.GetSession(upstreamid, true)
    s.delivery2(echo_p, subitem, upstreamid)
}
