package mqttp

import (
	"log/slog"
	"bytes"
	"fmt"
)

// Topic Filter and Subscription Options pair
type SubItem struct {
	Tf			string
	Options		byte
	Flags byte
    Subid MQTT_vuint32
}

func NewSubItem(opt byte) *SubItem {
	return &SubItem{Options: opt}
}

func (t *SubItem) SetSubID(id MQTT_vuint32) {
	t.Subid = id
}

func (t *SubItem) GetSubID() MQTT_vuint32 {
	return t.Subid
}

func (t *SubItem) SetValid(v bool) {
	if v {
		t.Flags |= maskValid
	} else {
		t.Flags &^= maskValid
	}
}

func (t *SubItem) GetValid() bool {
	return t.Flags & maskValid != 0
}

func (t *SubItem) SetExist(v bool) {
	if v {
		t.Flags |= maskExisting
	} else {
		t.Flags &^= maskExisting
	}
}

func (t *SubItem) GetExist() bool {
	return t.Flags & maskExisting != 0
}

func (t *SubItem) SetShared(v bool) {
	if v {
		t.Flags |= maskShared
	} else {
		t.Flags &^= maskShared
	}
}

func (t *SubItem) GetShared() bool {
	return t.Flags & maskShared != 0
}


func (t *SubItem) TF() string {
	return t.Tf
}

// QoS quality of service
func (t *SubItem) QoS() byte {
	return t.Options & maskSubscriptionQoS
}

// Options return byte
func (t *SubItem) GetOptions() byte {
	return t.Options
}

// NL No Local option
// V5.0 ONLY
func (t *SubItem) NL() bool {
	return (t.Options & maskSubscriptionNL) != 0
}

// V5.0 ONLY
func (t *SubItem) RAP() bool {
	return (t.Options & maskSubscriptionRAP) != 0
}

// V5.0 ONLY
func (t *SubItem) RH() byte {
	return (t.Options & maskSubscriptionRetainHandling) >> 4
}

type Subscribe struct {
	Header
	SubItemList [] *SubItem
}

var _ Packet = (*Subscribe)(nil)

func NewSubscribe(ver byte) *Subscribe {
	p := &Subscribe{Header:Header{version:ver, ptype:SUBSCRIBE}}
	p.ParseFlags(SUBSCRIBE.DefaultFlags())
	p.ResetProps()
	p.SubItemList = make([]*SubItem, 0)
	return p
}

func (this *Subscribe) ValidSubOps(ops byte) bool {
	if this.GetVersion()==MQTT311 {
		if ops & maskSubscriptionReservedV3 > 0 {
			return false
		}
	}
	if this.GetVersion()==MQTT50 {
		if ops & maskSubscriptionReservedV5 > 0 {
			return false
		}
		if (ops & maskSubscriptionRetainHandling) >> 4 == 3 {
			return false
		}
	}
	if ops & maskSubscriptionQoS > 2 {
		return false
	}
	return true
}

func (this *Subscribe) Unpack(rdata []byte) error {
	r := bytes.NewBuffer(rdata)
	// packet id
	pid, err := ReadUint16(r)
	if err != nil {
		slog.Error(fmt.Sprintf("Error parsing packet ID: %s", err))
		return CodeUnspecifiedError
	}
	if pid == 0 {
		slog.Error(fmt.Sprintf("Invalid packet ID: %d", pid))
		return CodeProtocolError
	}
	this.SetPacketID(pid)

	// property
	if this.GetVersion() == MQTT50 {
		err = this.ReadProps(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Failed reading properties: %s", err))
			return CodeProtocolError
		}
	}

	restLen := r.Len()
	if restLen == 0 {
		return CodeProtocolError
	} 

	subid := MQTT_vuint32(0)
	pv := this.GetProperty(Subscription_Identifier)
	if pv != nil  {
		subid = pv.(MQTT_vuint32)
	}

	for restLen > 0 {
		// topic filter
		tf, err := ReadUTF8String(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Error parsing topic filter: %s", err))
			return CodeUnspecifiedError
		}
		// sub options
		ops, err := ReadByte(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Error parsing sub options: %s", err))
			return CodeUnspecifiedError
		}
		if this.ValidSubOps(ops) {
			shared := SharedTopicRegexp.MatchString(tf)
			item := &SubItem{Tf:tf, Options:ops, Subid:subid}
			item.SetShared(shared)
			if shared && item.NL() {
				slog.Error(fmt.Sprintf("Error Share Sub with NL flag TF(%s) options(%02X)",tf, ops))
				return CodeUnspecifiedError
			}
			this.SubItemList = append(this.SubItemList, item)
			restLen -= (len(tf) + 2 + 1)
		} else {
			slog.Error(fmt.Sprintf("Invalid sub options: 0x%02X", ops))
			return CodeUnspecifiedError
		}
	}
	return nil
}

func (this *Subscribe) Pack() ([]byte, error) {
	buff := bytes.NewBuffer([]byte{})
	// packet id
	err := WriteUint16(buff, this.GetPacketID())
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding packet id: %s", err))
		return nil, err
	}

	// property
	if this.GetVersion()==MQTT50 {
		ppbytes := this.propset.PackProps(this.GetType())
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

	// topic filter options pairs
	for _, item := range this.SubItemList {
		// topic filter
		err = WriteString(buff, item.Tf)
		if err != nil {
			slog.Error(fmt.Sprintf("Error encoding topic filter: %s", err))
			return nil, err
		}
        // options
		err = WriteByte(buff, item.Options)
		if err != nil {
			slog.Error(fmt.Sprintf("Error encoding options: %s", err))
			return nil, err
		}
	}

	return buff.Bytes(), nil
}
