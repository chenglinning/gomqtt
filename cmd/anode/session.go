package main

import (
	"io"
	"net"
	"bufio"
	"errors"
	"bytes"
	"strings"
	"sync"
	"time"
	"fmt"
	"log/slog"
	"encoding/json/v2"
	"gomqtt/mqttp"
)

const (
	maskType   byte = 0xF0
	maskFlags  byte = 0x0F
	maskQos    byte = 0x06
	maskDup    byte = 0x08
	maskRetain byte = 0x01
)


const (
	SendQueueSize = 512               // 每个连接的发送队列长度
	WriteTimeout  = 30 * time.Second  // 单次写超时
	ReadTimeout   = 15 * time.Second  // 读空闲超时
)

const (
	ONLINE = 1
	OFFLINE = 0
	INC_APPREF = "_INC_APPREF_"
	DEC_APPREF = "_DEC_APPREF_"
)

// connection state
const (
    INITIATED uint8  = iota
    CONNECTING
    CONNECTED
    DISCONNECTED_BY_CLIENT
    DISCONNECTED_BY_SERVER
    KICKOUT
    CLOSING_FOR_EXCEPTION
    CLOSED4TIMEOUT
    CLOSED
    WAITING_EXPIRED
    EXPIRED
)

type FlyingMsg struct {
	Pub *mqttp.Publish
	NextPKType mqttp.PKType
}

type PickleFlyingMsg struct {
	Pickle []byte
	NextPKType mqttp.PKType
}

type SessionCtx struct {
	Subdb map[mqttp.TopicFilter]*mqttp.SubItem
	Incoming map[mqttp.PacketID]PickleFlyingMsg
	Outgoing map[mqttp.PacketID]PickleFlyingMsg
	CuurPid uint16
//	Timestamps int64
} 

type NotifyInfo struct {
	nodeid string `json:"nodeid"`
	appid string `json:"appid"`
	clientid string `json:"clientid"`
	timestamp string `json:"timestamps"`
	reason string `json:"reason"`
}

type Session struct {
	// tcp connection
	conn net.Conn
	conn_flags uint8
    new bool
	state uint8
	disconnect_rcode mqttp.ReasonCode
	// application ID
	appid AppID
	app *MQTTApp

	// mqtt version
	protocol_version uint8
	// client ID
	clientid mqttp.ClientID
	assigned_id bool
	request_response_information bool

	will_topic    mqttp.Topic
	will_message  []byte
	willpropset  *mqttp.PropertySet

	// subscription db
	subdb map[mqttp.TopicFilter]*mqttp.SubItem
    // incoming message in-flight
    incoming_inflight map[mqttp.PacketID]*FlyingMsg
	// outgoing in-flight window  
    outgoing_inflight map[mqttp.PacketID]*FlyingMsg
	// current pid
    curr_pid uint16
    //session expire interval
	sei uint32
	// server side alias
	curr_alias uint16 
    last_timestamp int64 // seconds
	keep_alive int
	received_bytes int
	receive_quota int
	send_quota int
	send_maximum_quota int
	alias_maximum uint16
	alias2topic_map map[uint16]mqttp.Topic // for client side
	topic2alias_map map[mqttp.Topic]uint16 // for server side
	maximum_packet_size int
	remote_addr string

    activity chan struct{}
    done chan struct{}
	done_expired chan struct{}

	sendChan  chan []byte    // 待发送数据队列
 //	closeChan chan struct{}  // 关闭信号
 //	closeOnce *ResettableOnce
	closeOnce *sync.Once
	
	wg sync.WaitGroup // 等待读写 goroutine 退出
    mu sync.Mutex // muxex lock
}

var ErrConnClosed = errors.New("connection closed")
// NewSession 创建一个连接会话封装
func NewSession(c net.Conn) *Session {
	return &Session{
		conn:      c,
		remote_addr: c.RemoteAddr().String(),
		sendChan:  make(chan []byte, SendQueueSize),
	//	closeChan: make(chan struct{}),
	//	closeOnce: &ResettableOnce{},
		closeOnce: &sync.Once{},
		subdb: make(map[mqttp.TopicFilter]*mqttp.SubItem),
		incoming_inflight: make(map[mqttp.PacketID]*FlyingMsg),
		outgoing_inflight: make(map[mqttp.PacketID]*FlyingMsg),
		alias2topic_map: make(map[uint16]mqttp.Topic),
		topic2alias_map: make(map[mqttp.Topic]uint16),
	    activity: make(chan struct{}),
    	done: make(chan struct{}),
		done_expired: make(chan struct{}),
		sei: uint32(CONF.Properties.SessionExpiryInterval),
	}
}

func (s *Session) Clear() {
	s.subdb = make(map[mqttp.TopicFilter]*mqttp.SubItem)
	s.curr_pid = 0
	s.sei = 0
	s.curr_alias = 0
	s.last_timestamp = 0
	clear(s.incoming_inflight)
	clear(s.outgoing_inflight)
	clear(s.alias2topic_map)
	clear(s.topic2alias_map)
}

func (s *Session) next_pid() uint16 {
	for {
		s.curr_pid = (s.curr_pid + 1) % 65535
		if s.curr_pid > 0 {
			break
		}
	}
	return s.curr_pid
}

func (s *Session) next_alias() uint16 {
	if s.alias_maximum == 0 {
		return 0
	}
	if s.curr_alias == s.alias_maximum {
		return 0
	}
	s.curr_alias += 1
	return s.curr_alias
}

func (s *Session) online() bool {
	return s.state == CONNECTED
}

func (s *Session) will_flag() bool {
	return (s.conn_flags & 0x04) != 0
}

func (s *Session) will_qos() byte {
	return (s.conn_flags & 0x18) >> 3
}

func (s *Session) will_retain() bool {
	return (s.conn_flags & 0x20) != 0
}

func (s *Session) verify_incoming_inflight_message(pid mqttp.PacketID, pktype mqttp.PKType) bool {
	if v, ok := s.incoming_inflight[pid]; ok {
		return v.NextPKType == pktype
	}
	return false
}

func (s *Session) verify_outgoing_inflight_message(pid mqttp.PacketID, pktype mqttp.PKType) bool {
	ret := false
	if v, ok := s.outgoing_inflight[pid]; ok {
		ret = v.NextPKType == pktype
	//	slog.Debug(fmt.Sprintf("*** NextPKType:%d pktype:%d ret:%v", v.NextPKType, pktype, ret))
		if ret {
			v.NextPKType = pktype + 2
		}
	}
	// slog.Debug(fmt.Sprintf("*** ret:%v", ret))
	return ret
}

func (s *Session) add_incoming_inflight_message(p *mqttp.Publish) {
	pid := p.GetPacketID()
	qos := p.GetQoS()
	if qos == 1 {
		s.incoming_inflight[pid] = &FlyingMsg{Pub:p, NextPKType:mqttp.RESERVED}
	} else if qos == 2 {
		s.incoming_inflight[pid] = &FlyingMsg{Pub:p, NextPKType:mqttp.PUBREL}
	}
}

func (s *Session) add_outgoing_inflight_message(p *mqttp.Publish) {
	pid := p.GetPacketID()
	qos := p.GetQoS()
	if qos == 1 {
		s.outgoing_inflight[pid] = &FlyingMsg{Pub:p, NextPKType:mqttp.PUBACK}
	} else if qos == 2 {
		s.outgoing_inflight[pid] = &FlyingMsg{Pub:p, NextPKType:mqttp.PUBREC}
	}
}

func (s *Session) remove_incoming_inflight_message(pid mqttp.PacketID) {
	delete(s.incoming_inflight, pid)
}

func (s *Session) remove_outgoing_inflight_message(pid mqttp.PacketID) {
	delete(s.outgoing_inflight, pid)
}
        
func (s *Session) have_received_incoming(pid mqttp.PacketID) bool {
	_, ok := s.incoming_inflight[pid]
	return ok
}

func (s *Session) set_clean_start(clean bool) {
	if clean {
		s.conn_flags |= 0x02
	} else {
		s.conn_flags &^= 0x02
	}
}

func (s *Session) is_clean_start() bool {
	return (s.conn_flags & 0x02) != 0
}

func (s *Session) get_outgoing_inflight_messages() map[mqttp.PacketID]*FlyingMsg {
	return s.outgoing_inflight
}

func (s *Session) get_outgoing_inflight_message(pid mqttp.PacketID) *FlyingMsg {
	return s.outgoing_inflight[pid]
}

func (s *Session) delivery2(p *mqttp.Publish, subitem *mqttp.SubItem, initiatorID mqttp.ClientID) bool {
	slog.Debug(fmt.Sprintf("RAP:%v NL:%v Options:%02X", subitem.RAP(), subitem.NL(), subitem.Options))
	if s.protocol_version == mqttp.MQTT50 && subitem.NL() {
	    fromid := p.GetFromId()
		if fromid == s.clientid {
			return false
		}
		if p.Expired() {
            slog.Debug(fmt.Sprintf("Expired topic(%s) (q%d r%d)) to %s", p.GetTopic(), p.GetQoS(), p.IsRetain(), s.clientid))
			return false
		}
	}

	slog.Debug(fmt.Sprintf("initiatorID:%s s.clientid:%s", initiatorID, s.clientid))
	if initiatorID != s.clientid {
		slog.Debug(fmt.Sprintf("s.mu.Lock ----"))
  		s.mu.Lock()
  		defer s.mu.Unlock()
		slog.Debug(fmt.Sprintf("s.mu.Lock ++++"))
	}

	p.UpdateExpiredInterval()
    // set version within s.SnedPacket(p)
	slog.Debug(fmt.Sprintf("RAP:%v NL:%v Options:%02X", subitem.RAP(), subitem.NL(), subitem.Options))
	if !subitem.RAP() {
		p.SetRetain(false)
	}
	topic := p.GetTopic()
	qos := min(p.GetQoS(), subitem.QoS())
	dup := mqttp.BoolToByte(p.IsDup())
	pid := p.GetPacketID()
	retain := mqttp.BoolToByte(p.IsRetain())
	p.SetQoS(qos)
	if s.protocol_version == mqttp.MQTT50 {
		if alias, ok := s.topic2alias_map[topic]; ok {
			p.SetProperty(mqttp.Topic_Alias, uint16(alias))
			p.SetTopic("")
		} else {
			alias = s.next_alias()
			if alias > 0 {
				s.topic2alias_map[topic] = alias
				p.SetProperty(mqttp.Topic_Alias, uint16(alias))
			}
		}
		subid := subitem.GetSubID()
		if subid > 0 {
			p.SetProperty(mqttp.Subscription_Identifier, subid)
		}
	}

	if qos == 0 { // QOS0
		if s.state == CONNECTED {
    		s.SendPacket(p)
			s.app.IncSentMsgCount(false)
			slog.Debug(fmt.Sprintf("S PUBLISH %s (d%d q%d r%d m%d v%d) app:%s cid:%s", topic, dup, qos, retain, pid, s.protocol_version, s.appid, s.clientid))
			return true
		} else {
			return false
		}
	}
	pid = s.next_pid()
	p.SetDup(false)
	dup = 0
	p.SetPacketID(pid)
	if s.state == CONNECTED {
		if s.send_quota > 0 {
			s.send_quota -= 1
            s.app.IncSentMsgCount(false)
    		s.SendPacket(p)
			slog.Debug(fmt.Sprintf("S PUBLISH %s (d%d q%d r%d m%d v%d) app:%s cid:%s", topic, dup, qos, retain, pid, s.protocol_version, s.appid, s.clientid))
		} else {
            slog.Warn(fmt.Sprintf("Server send_quoto exhaustion. app:%s cid:%s", s.appid, s.clientid))
		}
	}
	p.SetTopic(topic)
	s.add_outgoing_inflight_message(p)
	return true
}

func (s *Session) resume() bool {
	for pid, fly := range s.outgoing_inflight {
		p := fly.Pub
		if p.GetType()==mqttp.PUBLISH {
			topic := p.GetTopic()
			qos := p.GetQoS()
			dup := true
			retain := mqttp.BoolToByte(p.IsRetain())
			p.SetDup(dup)
			if p.Expired() {
				slog.Warn(fmt.Sprintf("Resume PUBLISH %s (d%d q%d r%d m%d v%d) app:%s cid:%s", topic, dup, qos, retain, pid, s.protocol_version, s.appid, s.clientid))
				continue
			} else {
				if qos == 1 {
					fly.NextPKType = mqttp.PUBACK
				} else {
					fly.NextPKType = mqttp.PUBREC
				}
				s.SendPacket(p)
				s.app.IncSentMsgCount(false)
				slog.Debug(fmt.Sprintf("S PUBLISH %s (d%d q%d r%d m%d v%d) app:%s cid:%s", topic, dup, qos, retain, pid, s.protocol_version, s.appid, s.clientid))
			}
		} 
	}
	return true
}

func (s *Session) VerifyTopicFilter(tf mqttp.TopicFilter) bool {
	if len(tf)==0 {
		return false
	}
	parts := strings.Split(tf, "/")
	if len(parts) > CONF.Common.MaximumTopicLevel {
		slog.Error(fmt.Sprintf("tf(%s) Level > %d peer:%s", tf, CONF.Common.MaximumTopicLevel, s.remote_addr))
		return false
	}
	if mqttp.TopicFilterRegexp.MatchString(tf) != true {
        slog.Error(fmt.Sprintf("Verify topic filter fail. TF(%s) peer:%s"), tf, s.remote_addr)
		return false
	}
	return true
}

func (s *Session) VerifyTopic(topic mqttp.Topic) bool {
	if len(topic) == 0 {
		return false
	}
	parts := strings.Split(topic, "/")
	if len(parts) > CONF.Common.MaximumTopicLevel {
		slog.Error(fmt.Sprintf("Topic(%s) Level > %d peer(%s)", topic, CONF.Common.MaximumTopicLevel, s.remote_addr))
		return false
	}
	if mqttp.TopicPublishRegexp.MatchString(topic) != true {
        slog.Error(fmt.Sprintf("Verify topic fail. Topic(%s) peer(%s)", topic, s.remote_addr))
		return false
	}
	return true

}

func (s *Session) handle(p mqttp.Packet) {
	active := struct{}{}
	if s.state == CONNECTED {
		s.activity <- active
	}
	switch v := p.(type) {
		case *mqttp.Connect:
			s.handle_connect(v)
		case *mqttp.Publish:
			s.handle_publish(v)
		case *mqttp.PubAck:
			s.handle_puback(v)
		case *mqttp.PubRec:
			s.handle_pubrec(v)
		case *mqttp.PubRel:
			s.handle_pubrel(v)
		case *mqttp.PubComp:
			s.handle_pubcomp(v)
		case *mqttp.Subscribe:
			s.handle_subscribe(v)
		case *mqttp.UnSubscribe:
			s.handle_unsubscribe(v)
		case *mqttp.PingReq:
			s.handle_pingreq(v)
		case *mqttp.Disconnect:
			s.handle_disconnect(v)
	}
}

func (s *Session) SendPacket(p mqttp.Packet) error {
	var buf bytes.Buffer
	w := io.Writer(&buf)
	p.SetVersion(s.protocol_version)
	err := mqttp.WritePacket(w, p)
	if err != nil {
		slog.Error(fmt.Sprintf("SendPacket Error: %v", err))
		return err
	}
	data := buf.Bytes()
	s.sendChan <- data
	return nil
}

func (s *Session) Close() {
	s.closeOnce.Do(func() {
		slog.Debug("closeOnce.Do")
		close(s.done)
		close(s.sendChan)
	//	close(s.activity)
		_ = s.conn.Close()
		s.delivery_will_message()
		slog.Debug(fmt.Sprintf("s.state:%d", s.state))
		if (s.state > CONNECTING) {
			s.notify_status(OFFLINE,"closed")
		} 
		if s.state < DISCONNECTED_BY_CLIENT {
			s.state = CLOSED
		}
	})
}

func (s *Session) ReadPacket()(mqttp.Packet, error) {
	buffer := make([]byte, 1)
	_, err := io.ReadFull(s.conn, buffer)
	
	if err != nil {
		slog.Error(err.Error())
		return nil, err
	}

	pktype := mqttp.PKType((buffer[0] & maskType) >> 4)
	flags :=  buffer[0] & maskFlags

	remLen, err := mqttp.ReadUvarint(s.conn)
	if err != nil {
		slog.Error(err.Error())
		return nil, err
	}

	psize := 1 + mqttp.VLen(remLen) + int(remLen)
	if psize > CONF.Properties.MaximumPacketSize {
		slog.Error(fmt.Sprintf("Packet size too large. %d > %d", psize, CONF.Properties.MaximumPacketSize))
		return nil, mqttp.CodePacketTooLarge
	}

	pkt, err := mqttp.NewPacket(s.protocol_version, pktype, flags)

	if err != nil {
		slog.Error(err.Error())
		return nil, err
	}
	pkt.SetPacketSize(psize)

	rdata := make([]byte, remLen)
	n, err := io.ReadFull(s.conn, rdata)
	if err != nil {
		slog.Error(err.Error())
		return nil, err
	}
	if n != int(remLen) {
		slog.Error("failed to read remained data")
		return nil, mqttp.CodeMalformedPacket
	}

	err = pkt.Unpack(rdata)
	return pkt, err
}

func (s *Session) ReadLoop() {
	slog.Info(fmt.Sprintf("session loop for peer: %s", s.remote_addr))
	defer s.Close()
	_ = s.conn.SetReadDeadline(time.Now().Add(ReadTimeout))
	for {
	 	pkt ,err := s.ReadPacket()
		s.last_timestamp = time.Now().Unix()
		if err != nil {
			if errors.Is(err, io.EOF) {
			//	s.state = CLOSED
				slog.Error(fmt.Sprintf("connection closed by %s", s.remote_addr))
			} else {
				slog.Error(fmt.Sprintf("read error from %s: %v", s.remote_addr, err))
			}
			break
		}
		s.handle(pkt)
	}
	slog.Info(fmt.Sprintf("ReadLoop exit. aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
}

func (s *Session) WriteLoop() {
	s.sendChan = make(chan []byte, SendQueueSize)
	bw := bufio.NewWriter(s.conn)
	defer func() {
		_ = bw.Flush()
	//	s.Close()
		s.conn.Close()
	}()
    //_ = s.conn.SetWriteDeadline(time.Time{})
	for data := range s.sendChan {
		_ = s.conn.SetWriteDeadline(time.Now().Add(WriteTimeout))
			if _, err := bw.Write(data); err != nil {
				slog.Error(fmt.Sprintf("write error: %v", err))
				return
			}
			if len(s.sendChan) == 0 {
				if err := bw.Flush(); err != nil {
					slog.Error(fmt.Sprintf("flush error: %v", err))
					return
				}
			}
	}
	slog.Info(fmt.Sprintf("WriteLoop exit. aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
}

func (s *Session) KeepAliveLoop() {
	idleTimeout := time.Duration(s.keep_alive*15/10) * time.Second
    timer := time.NewTimer(idleTimeout)
	defer s.Close()
    defer timer.Stop()
    for {
        select {
        case <-timer.C:
			slog.Error("Time out")
			s.state = CLOSED4TIMEOUT
			return
		case <- s.activity:
			select {
			case <-timer.C:
			default:
			}
			timer.Reset(idleTimeout)
        case <-s.done:
            return
        }
    }
}

func (s *Session) WaitSessionExpired() {
	idleTimeout := time.Duration(s.sei) * time.Second
    timer := time.NewTimer(idleTimeout)
	t := <- timer.C
	slog.Info(fmt.Sprintf("session expired at %v", t))
	timer.Stop()
}

func (s *Session) Loop() {
	go s.WriteLoop()
	go s.ReadLoop()
}

func (s *Session) send_connack(ack_flags byte, rcode mqttp.ReasonCode) {
	p := mqttp.NewConnAck(ack_flags, rcode, s.protocol_version)
	if s.protocol_version == mqttp.MQTT50 && rcode == mqttp.CodeSuccess {
		p.SetProperty(mqttp.Session_Expiry_Interval, CONF.Properties.SessionExpiryInterval)
		p.SetProperty(mqttp.Receive_Maximum, CONF.Properties.ReceiveMaximum)		
		p.SetProperty(mqttp.Maximum_QoS, CONF.Properties.MaximumQoS)	
		p.SetProperty(mqttp.Retain_Available, CONF.Properties.RetainAvailable)		
		p.SetProperty(mqttp.Maximum_Packet_Size, CONF.Properties.MaximumPacketSize)		
		if s.assigned_id {
			p.SetProperty(mqttp.Assigned_Client_Identifier, s.clientid)
		}
		p.SetProperty(mqttp.Topic_Alias_Maximum, CONF.Properties.TopicAliasMaximum)	
		p.SetProperty(mqttp.Reason_String, rcode.String())
		p.SetProperty(mqttp.Wildcard_Subscription_Available, CONF.Properties.WildcardSubscriptionAvailable)	
		p.SetProperty(mqttp.Shared_Subscription_Available, CONF.Properties.SharedSubscriptionAvailable)
		p.SetProperty(mqttp.Server_Keep_Alive, s.keep_alive)	
		if s.request_response_information {
			p.SetProperty(mqttp.Response_Information, CONF.Properties.ResponseInformation)	
		}
	}

	s.SendPacket(p)
	
	if rcode == mqttp.CodeSuccess {
		s.state = CONNECTED
		go s.KeepAliveLoop()
		slog.Info(fmt.Sprintf("S CONNACK Reason:%s  aid(%s) cid(%s) peer(%s)", rcode.String(), s.appid, s.clientid, s.remote_addr))
		s.notify_status(ONLINE, "connect")
	}
}

func (s *Session) send_disconnect(rcode mqttp.ReasonCode) {
	p := mqttp.NewDisconnect(s.protocol_version)
	if s.protocol_version == mqttp.MQTT50 {
		p.SetReasonCode(rcode)
		p.SetProperty(mqttp.Reason_String, rcode.String())
		s.SendPacket(p)
		slog.Info(fmt.Sprintf("S DISCONNECT Reason:%s  aid(%s) cid(%s) peer(%s)", rcode.String(), s.appid, s.clientid, s.remote_addr))
	}
	s.state = DISCONNECTED_BY_SERVER
	s.disconnect_rcode = rcode
	s.Close()
}

func (s *Session) notify_status(status int, reason string) {
	if s.appid == BridgeAppID {
		return
	}
	notifyinfo := NotifyInfo{
		nodeid: FreeMQTTDB.nodeid,
		appid: s.appid,
		clientid: s.clientid,
		timestamp: fmt.Sprintf("%s", time.Now().Format("2006-01-02 15:04:05.000")),
		reason: reason,
	}
	var topic string = ""
	var brodcast_topic string = ""

	if status == ONLINE {
		topic = "$SYS/ONLINE"
        brodcast_topic = INC_APPREF
	} else if status == OFFLINE {
		topic = "$SYS/OFFLINE"
        brodcast_topic = DEC_APPREF
	} else {
		return
	}

	json_data, _ := json.Marshal(notifyinfo)
	p := mqttp.NewPublish(s.protocol_version)
	p.SetTopic(topic)
	p.SetQoS(1)
	p.SetProperty(mqttp.Message_Expiry_Interval, CONF.Properties.MessageExpiryInterval)
	p.SetPayload(json_data)
	s.app.Dispatch(p, s.clientid)

	p2 := mqttp.NewPublish(mqttp.MQTT50)
	p2.SetTopic(brodcast_topic)
	p2.SetQoS(1)
	p2.SetPayload([]byte{})
	s.app.BroadcastUpstream(p2, s.clientid)
}

func (s *Session) send_puback(pid mqttp.PacketID, rcode mqttp.ReasonCode) {
	p := mqttp.NewPubAck(s.protocol_version, pid, rcode)
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S PUBACK (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
}

func (s *Session) send_pubrec(pid mqttp.PacketID, rcode mqttp.ReasonCode) {
	p := mqttp.NewPubRec(s.protocol_version, pid, rcode)
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S PUBREC (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
}

func (s *Session) send_pubrel(pid mqttp.PacketID, rcode mqttp.ReasonCode) {
	p := mqttp.NewPubRel(s.protocol_version, pid, rcode)
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S PUBREL (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
}

func (s *Session) send_pubcomp(pid mqttp.PacketID, rcode mqttp.ReasonCode) {
	p := mqttp.NewPubComp(s.protocol_version, pid, rcode)
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S PUBCOMP (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
}

func (s *Session) send_pingesp() {
	p := mqttp.NewPingResp()
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S PINGRESP aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
}

func (s *Session) send_suback(pid mqttp.PacketID, rcodes []mqttp.ReasonCode) {
	p := mqttp.NewSubAck(s.protocol_version, pid, rcodes)
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S SUBACK (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
}

func (s *Session) send_unsuback(pid mqttp.PacketID, rcodes []mqttp.ReasonCode) {
	p := mqttp.NewUnSubAck(s.protocol_version, pid, rcodes)
	s.SendPacket(p)
	slog.Debug(fmt.Sprintf("S UNSUBACK (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
}

func (s *Session) handle_connect(p *mqttp.Connect) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conn.SetReadDeadline(time.Time{})
	if s.state != INITIATED {
		slog.Error(fmt.Sprintf("error state: %d: %s", s.state, s.remote_addr))
		s.Close()
		return
	}
	s.state = CONNECTING
	s.clientid = p.ClientID()
	s.assigned_id = p.IsAssignedID()
	s.keep_alive = int(p.KeepAlive())
	s.will_topic = p.WillTopic()
	s.will_message = p.WillMessage()
	s.protocol_version = p.GetVersion()
	s.conn_flags = p.ConnFlags()
	s.willpropset = p.GetWillPropset()

	token := p.Password()
	slog.Debug(fmt.Sprintf("token:%s", token))
	appid, err := VerifyToken(token)
	if err != nil {
		slog.Error(fmt.Sprintf("VerifyToken error: %v peer(%s)", err, s.remote_addr))
		rcode := mqttp.CodeRefusedBadUsernameOrPassword
		s.send_connack(0x00, rcode)
		s.Close()
        slog.Error(fmt.Sprintf("Connection be closed. Reason: %s  peer(%s)", rcode.Error(), s.remote_addr))
		return
 	}
	s.appid = appid
	s.app = FreeMQTTDB.GetApp(appid)

	s.receive_quota = CONF.Properties.ReceiveMaximum

	v := p.GetProperty(mqttp.Receive_Maximum)
	if v == nil {
		s.send_quota = 128
		s.send_maximum_quota = 128
	} else {
		s.send_quota = int(v.(mqttp.MQTT_uint16))
		s.send_maximum_quota = s.send_quota
	}

	v = p.GetProperty(mqttp.Topic_Alias_Maximum)
	if v == nil {
		s.alias_maximum = 0
	} else {
		s.alias_maximum = v.(mqttp.MQTT_uint16)
	}

	v = p.GetProperty(mqttp.Request_Response_Information)
	if v== nil {
		s.request_response_information = false	
	} else {
		s.request_response_information = v.(mqttp.MQTT_uint8) == 0x01
	}
	
	keep_alive := int(p.KeepAlive())
	if keep_alive > 0 {
		s.keep_alive = keep_alive
	} else {
		s.keep_alive = CONF.Properties.ServerKeepAlive
	}

	clean_start := mqttp.BoolToByte(p.IsClean())
    slog.Info(fmt.Sprintf("R CONNECT (c%d k%d v%d) aid(%s) cid(%s) receive_maximum:%d peer(%s}", 
	                      clean_start, s.keep_alive, s.protocol_version, s.appid, s.clientid, s.send_quota, s.remote_addr))

	if FreeMQTTDB.conn_num == FreeMQTTDB.license.MaxConnPerNode {
		rcode := mqttp.CodeQuotaExceeded
		s.send_connack(0x00, rcode)
        slog.Warn(fmt.Sprintf("Connection number > %d peer (%s)", FreeMQTTDB.license.MaxConnPerNode, s.remote_addr))

		s.Close()
        slog.Warn(fmt.Sprintf("Connection be closed. Reason: %s peer (%s)", rcode.Error(), s.remote_addr))

		return 
	}

	present := s.app.SessionPresent(s.clientid, true)
	slog.Info(fmt.Sprintf("present(%d) clean_start(%d) aid(%s) cid(%s) peer (%s)", mqttp.BoolToByte(present), mqttp.BoolToByte(p.IsClean()), s.appid, s.clientid, s.remote_addr))

	if p.IsClean() {
		s.app.AddSession(s)
        // clear the session of other node
        s.app.ClearSessionFromOtherNode(s.clientid)
		s.send_connack(0x00, mqttp.CodeSuccess)
	} else if present {
		old_s := s.app.GetSession(s.clientid, true)
		s.new = false
		s.subdb = old_s.subdb
		s.curr_pid = old_s.curr_pid
		s.incoming_inflight = old_s.incoming_inflight
		s.outgoing_inflight = old_s.outgoing_inflight
		s.app.AddSession(s)
		if old_s.state == CONNECTED {
			old_s.state = KICKOUT
			old_s.send_disconnect(mqttp.CodeSessionTakenOver)
            slog.Info(fmt.Sprintf("KICKOUT aid(%s) cid(%s) peer(%s)", old_s.appid, old_s.clientid, old_s.remote_addr))
		}
		bapp := FreeMQTTDB.GetApp(BridgeAppID)
		if bapp.SessionCount(true) > 0 {
			s.app.CheckSessionFromOtherNode(s.clientid)
		} else {
			s.send_connack(0x01, mqttp.CodeSuccess)
            s.resume()
		}
	} else {
		s.app.AddSession(s)
		bapp := FreeMQTTDB.GetApp(BridgeAppID)
		if bapp.SessionCount(true) > 0 {
			s.app.CheckSessionFromOtherNode(s.clientid)
		} else {
			s.send_connack(0x00, mqttp.CodeSuccess)
		}
	}
}

func (s *Session) handle_publish(p *mqttp.Publish) {
	s.mu.Lock()
	defer s.mu.Unlock()
	qos := p.GetQoS()
	pid := p.GetPacketID()
	topic := p.GetTopic()
	retain := mqttp.BoolToByte(p.IsRetain())
	dup := mqttp.BoolToByte(p.IsDup())
	if qos == 0 && dup == 1 {
		s.send_disconnect(mqttp.CodeProtocolError)
		slog.Error(fmt.Sprintf("Session be closed. Reason: ProtocolError (d%d q%s) aid(%s) cid(%s) peer(%s)", dup, qos, s.appid, s.clientid, s.remote_addr))
		return
	}
	if s.protocol_version == mqttp.MQTT50 {
		p.DeleteProperty(mqttp.Subscription_Identifier)
		alias := p.GetTopicAlias()
		if alias > 0 {
			if int(alias) > CONF.Properties.TopicAliasMaximum {
				slog.Error(fmt.Sprintf("Invalid topic alias(%d) topic:%s aid(%s) cid(%s) peer(%s)", alias,  topic, s.appid, s.clientid, s.remote_addr))
				s.send_disconnect(mqttp.CodeInvalidTopicAlias)
				return
			}
		}
		if len(topic) > 0 {
			s.alias2topic_map[alias] = topic
		} else {
			if v, ok := s.alias2topic_map[alias]; ok {
				topic = v
				p.SetTopic(topic)
			} else {
				slog.Error(fmt.Sprintf("Invalid topic alias(%d) aid(%s) cid(%s) peer(%s)", alias,  s.appid, s.clientid, s.remote_addr))
				s.send_disconnect(mqttp.CodeProtocolError)
				return
			}
		}
	}
	slog.Debug(fmt.Sprintf("R PUBLISH topic:%s (d%d q%d r%d m%d v%d) aid(%s) cid(%s) peer(%s)", topic, dup, qos, retain, pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	if s.VerifyTopic(topic) == false {
		s.send_disconnect(mqttp.CodeInvalidTopicName)
		slog.Debug(fmt.Sprintf("Invalid topic:%s aid(%s) cid(%s) peer(%s)", topic, s.appid, s.clientid, s.remote_addr))
	}
	rcode := mqttp.CodeSuccess
	if qos > 0 && dup == 0 {
		if s.receive_quota == 0 {
			rcode = mqttp.CodeQuotaExceeded
			slog.Warn(fmt.Sprintf("QutaExceeded %d aid(%s) cid(%s) peer(%s)", s.send_maximum_quota, s.appid, s.clientid, s.remote_addr))
		} else {
			s.receive_quota -= 1
		}
	}
	if qos == 1 {
		s.send_puback(pid, rcode)
		s.receive_quota += 1
	} else if qos == 2 {
		if _, ok := s.incoming_inflight[pid]; !ok {
			s.add_incoming_inflight_message(p)
		}
		s.send_pubrec(pid, rcode)
	}
	s.app.IncReceivedMsgCount(true)
	p.SetFromId(s.clientid)
	payload := p.GetPayload()
	if retain == 1 {
		if len(payload) > 0 {
			s.app.StoreRetainMsg(p)
			s.app.Dispatch(p, s.clientid)
		} else {
			s.app.RemoveRetainMsg(p)
		}
	} else {
		s.app.Dispatch(p, s.clientid)
	}
}

func (s *Session) handle_puback(p *mqttp.PubAck) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := p.GetPacketID()
	slog.Debug(fmt.Sprintf("R PUBACK (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	if s.verify_outgoing_inflight_message(pid, mqttp.PUBACK) {
		s.send_quota += 1
		s.remove_outgoing_inflight_message(pid)
	} else {
		s.send_disconnect(mqttp.CodeProtocolError)
		slog.Error(fmt.Sprintf("Not expected PUBACK packet. aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
	}
}

func (s *Session) handle_pubrec(p *mqttp.PubRec) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := p.GetPacketID()
	slog.Debug(fmt.Sprintf("R PUBREC (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	if s.verify_outgoing_inflight_message(pid, mqttp.PUBREC) {
		s.send_pubrel(pid, mqttp.CodeSuccess)
	} else {
		s.send_disconnect(mqttp.CodeProtocolError)
		slog.Error(fmt.Sprintf("Not expected PUBREC packet. aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
		return
	}
}

func (s *Session) handle_pubrel(p *mqttp.PubRel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := p.GetPacketID()
	slog.Debug(fmt.Sprintf("R PUBREL (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	if s.verify_incoming_inflight_message(pid, mqttp.PUBREL) {
		s.receive_quota += 1
		s.send_pubcomp(pid, mqttp.CodeSuccess)
		s.remove_incoming_inflight_message(pid)
	} else {
		s.send_disconnect(mqttp.CodeProtocolError)
		slog.Error(fmt.Sprintf("Not expected PUBREL packet. aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
		return
	}
}

func (s *Session) handle_pubcomp(p *mqttp.PubComp) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := p.GetPacketID()
	slog.Debug(fmt.Sprintf("R PUBCOMP (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	if s.verify_outgoing_inflight_message(pid, mqttp.PUBCOMP) {
		s.send_quota += 1
		s.remove_outgoing_inflight_message(pid)
	} else {
		s.send_disconnect(mqttp.CodeProtocolError)
		slog.Error(fmt.Sprintf("Not expected PUBCOM packet. pid(%d) aid(%s) cid(%s) peer(%s)", pid, s.appid, s.clientid, s.remote_addr))
		return
	}
}

func (s *Session) handle_pingreq(p *mqttp.PingReq) {
	slog.Debug(fmt.Sprintf("R PINGREQ aid(%s) cid(%s) peer(%s)", s.appid, s.clientid, s.remote_addr))
	s.send_pingesp()
}

func (s *Session) handle_subscribe(p *mqttp.Subscribe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rcodes := make([]mqttp.ReasonCode, 0)
	pid := p.GetPacketID()
	slog.Debug(fmt.Sprintf("R SUBSCRIBE (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	for i, v := range p.SubItemList {
		tf := v.TF()
		if s.VerifyTopicFilter(tf) {
			rcodes = append(rcodes, mqttp.ReasonCode(v.QoS()))
			v.SetValid(true)
			s.app.AddSub(v, s.clientid)
		} else {
			v.SetValid(false)
			if s.protocol_version == mqttp.MQTT50 {
				rcodes = append(rcodes, mqttp.CodeInvalidTopicFilter)
			} else { // MQTT311
				rcodes = append(rcodes, mqttp.CodeUnspecifiedError)
			}
		}
		slog.Debug(fmt.Sprintf("item[%d] tf(%s) qos(%d) options(%02X) valid(%v) peer(%s)", i, tf, v.QoS(), v.Options, v.GetValid(), s.remote_addr))
	}
	s.send_suback(pid, rcodes)
	s.app.DispatchRetainMessage(p, s.clientid)
	s.app.FetchRetainMessageFromOtherNodes(p, s.clientid)
}

func (s *Session) handle_unsubscribe(p *mqttp.UnSubscribe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rcodes := make([]mqttp.ReasonCode, 0)
	pid := p.GetPacketID()
	slog.Debug(fmt.Sprintf("R UNSUBSCRIBE (m%d v%d) aid(%s) cid(%s) peer(%s)", pid, s.protocol_version, s.appid, s.clientid, s.remote_addr))
	valid := true
	for i, tf := range p.TFList {
		if s.VerifyTopicFilter(tf) {
			rcodes = append(rcodes, mqttp.CodeSuccess)
			s.app.RemoveSub(tf, s.clientid)
			valid = true
		} else {
			if s.protocol_version == mqttp.MQTT50 {
				rcodes = append(rcodes, mqttp.CodeInvalidTopicFilter)
			} else {
				rcodes = append(rcodes, mqttp.CodeUnspecifiedError)
			}
			valid = false
		}
		slog.Debug(fmt.Sprintf("item[%d] tf(%s) valid(%v) peer(%s)", i, tf, valid, s.remote_addr))
	}
	s.send_unsuback(pid, rcodes)	
}

func (s *Session) handle_disconnect(p *mqttp.Disconnect) {
	s.mu.Lock()
	defer s.mu.Unlock()
	//	defer s.Close()
	if s.protocol_version == mqttp.MQTT311 {
		slog.Debug(fmt.Sprintf("R DISCONNECT aid(%s) cid(%s) ver(%d) peer(%s)", s.appid, s.clientid, s.protocol_version, s.remote_addr))
		return
	}
	/*
	sei0 := s.sei
	sei := uint32(0)
	if sei2, ok := p.GetProperty(mqttp.Session_Expiry_Interval).(uint32); ok {
		sei = sei2
	} 
	slog.Debug(fmt.Sprintf("aid(%s) cid(%s) state(%d) sei0(%d) sei(%d) peer(%s)", s.appid, s.clientid, s.state, sei0, sei, s.remote_addr))
	*/

	s.disconnect_rcode = p.GetReasonCode()

	slog.Debug(fmt.Sprintf("R DISCONNECT Reason(%s) aid(%s) cid(%s) ver(%d) peer(%s)", s.disconnect_rcode.Error(), s.appid, s.clientid, s.protocol_version, s.remote_addr))

	s.state = DISCONNECTED_BY_CLIENT
	if s.disconnect_rcode == mqttp.CodeDisconnectWithWillMessage {
		s.delivery_will_message()
	}
}

func (s *Session) delivery_will_message() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.will_flag() == false {
		return
	}
	slog.Debug(fmt.Sprintf("Will message s.state(%d) rcode(%02x) reason(%s)", s.state, byte(s.disconnect_rcode), s.disconnect_rcode.Error()))

	if s.state == DISCONNECTED_BY_CLIENT && s.disconnect_rcode == mqttp.CodeSuccess {
		return
	}

	p := mqttp.NewPublish(s.protocol_version)
	p.SetTopic(s.will_topic)
	p.SetQoS(s.will_qos())
	p.SetRetain(s.will_retain())
	p.SetPayload(s.will_message)
	p.SetProps(s.willpropset)

	will_delay, ok := p.GetProperty(mqttp.Will_Delay_Interval).(uint32)
	if ok && will_delay > 0 {
		time.Sleep(time.Duration(will_delay) * time.Second)	
	} 
	if s.will_retain() {
		s.app.StoreRetainMsg(p)
	}
	expire_internal := p.ExpiredInterval()
	p.SetExpiredAt(time.Now().Unix()+int64(expire_internal))
	slog.Debug(fmt.Sprintf("will message topic:%s qos:%d  aid(%s) cid(%s) peer(%s)", s.will_topic, s.will_qos(), s.appid, s.clientid, s.remote_addr))
	s.app.Dispatch(p, s.clientid)
}

func (s *Session) context_packle() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	sctx := &SessionCtx{
		Subdb: s.subdb,
		Incoming: make(map[mqttp.PacketID]PickleFlyingMsg, len(s.incoming_inflight)),
	    Outgoing: make(map[mqttp.PacketID]PickleFlyingMsg, len(s.outgoing_inflight)),
		CuurPid: s.curr_pid,
	} 
	for k, v := range s.incoming_inflight {
	    pdata := mqttp.PackFullPacket(v.Pub)
		sctx.Incoming[k] = PickleFlyingMsg{Pickle: pdata, NextPKType: v.NextPKType}
	}
	for k, v := range s.outgoing_inflight {
	    pdata := mqttp.PackFullPacket(v.Pub)
		sctx.Outgoing[k] = PickleFlyingMsg{Pickle: pdata, NextPKType: v.NextPKType}
	}
    buf := mqttp.CodecEncode(sctx)
	return buf
}
