package mqttp

import (
	"log/slog"
	"bytes"
	"fmt"
	"time"
)

type Publish struct {
	Header
	topic     string
	expire_at int64
	payload   []byte
	from_id string
}

var _ Packet = (*Publish)(nil)

func NewPublish(version byte) *Publish {
	p := &Publish{Header: Header{version:version, ptype: PUBLISH}}
	p.ResetProps()
	return p
}

func (this *Publish) GetTopic() string {
	return this.topic
}

func (this *Publish) GetTopicAlias() TopicAlias {
	v := this.GetProperty(Topic_Alias)
	if v==nil {
        return 0
	}
	return TopicAlias(v.(uint16))
}

func (this *Publish) SetTopic(topic string) {
	this.topic = topic
}

func (this *Publish) SetFromId(id ClientID) {
	this.from_id = id
}

func (this *Publish) GetFromId() ClientID {
	return this.from_id
}

func (this *Publish) SetPayload(payload []byte) {
	this.payload = payload
}

func (this *Publish) SetExpiredAt(expire_at int64) {
	this.expire_at = expire_at
}

func (this *Publish) GetPayload() ([]byte) {
	return this.payload
}

func (this *Publish) Expired() bool {
	// check if expired 
	if this.expire_at == 0 {
		return false
	}
	now := time.Now().Unix()
	return now >= this.expire_at
}

func (this *Publish) ExpiredInterval() uint32 {
	pv := this.GetProperty(Message_Expiry_Interval)
	if pv==nil {
        return 315360000   // 10 years
	}
	return pv.(uint32)
}

func (this *Publish) SetExpiredInterval(val int) error {
	return this.SetProperty(Message_Expiry_Interval, uint32(val))
}

func (this *Publish) UpdateExpiredInterval() error {
	now := time.Now().Unix()
	epi := int(this.expire_at - now)
	if epi > 0 {
		return this.SetProperty(Message_Expiry_Interval, uint32(epi))
	}
	return nil
}

func (this *Publish) Unpack(rdata []byte) error {
	r := bytes.NewBuffer(rdata)
	// topic name
	topic, err := ReadUTF8String(r)
	if err != nil {
		slog.Error(fmt.Sprintf("Error parsing topic name: %s", err))
		return CodeUnspecifiedError
	}
	if !IsValidTopic(topic) {
		slog.Error(fmt.Sprintf("Invalid topic name: %s", topic))
		return CodeInvalidTopicName
	}
	this.topic = topic

	// packet id
	if this.GetQoS() > 0 {
		pid, err := ReadUint16(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Error parsing packet ID: %s", err))
			return CodeUnspecifiedError
		}
		if pid == 0 {
			slog.Error(fmt.Sprintf("Invalid packet ID: %d", pid))
			return CodeUnspecifiedError
		}
		this.SetPacketID(pid)
	}

	// property
	if this.GetVersion() == MQTT50 {
		err = this.ReadProps(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Failed reading properties: %s", err))
			return ErrMalformedStream
		}
	}

    // payload
	payload, err := ReadRestData(r)
	if err != nil {
		slog.Error(fmt.Sprintf("Error parsing payload: %s", err))
		return CodeUnspecifiedError
	}
	this.payload = payload
	
	// expire at 
	if this.GetVersion() == MQTT50 {
		interval := this.ExpiredInterval()
		this.expire_at = time.Now().Unix() + int64(interval)
	} else {
		this.expire_at = 0 // never 
	}
	return nil
}

func (this *Publish) Pack() ([]byte, error) {
	buff := bytes.NewBuffer([]byte{})
	// topic
	err := WriteString(buff, this.topic)
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding topic: %s", err))
		return nil, err
	}
	// packet id
	if this.GetQoS() > 0 {
		err = WriteUint16(buff, this.GetPacketID())
		if err != nil {
			slog.Error(fmt.Sprintf("Error encoding packet id: %s", err))
			return nil, err
		}
	}
	// property
	if this.GetVersion()==MQTT50 {
		ppbytes := this.PackProps()
		// propertiy len
		plen := len(ppbytes)
		err = WriteUvarint(buff, uint32(plen))
		if err != nil {
			slog.Error(fmt.Sprintf("Error encoding property length: %s", err))
			return nil, err
		}
		// property content
		if plen>0 {
			_, err = buff.Write(ppbytes)
			if err != nil {
				slog.Error(fmt.Sprintf("Error encoding property: %s", err))
				return nil, err
			}
		}
	}
	_, err = buff.Write(this.payload)
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding payload: %s", err))
		return nil, err
	}
	
	return buff.Bytes(), nil
}

func (this *Publish) GetUserPropertyMap() (map[string]string) {
    ppdict := make(map[string]string)
    ppv := this.GetProperty(User_Property)
	if ppv != nil {
        if userpps, ok := ppv.([]StringPair); ok {
			for _, u := range userpps {
				ppdict[u.k] = u.v
			}
		}
	}
	return ppdict
}
