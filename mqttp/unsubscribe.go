package mqttp

import (
	"log/slog"
	"bytes"
	"fmt"
)

type UnSubscribe struct {
	Header
	TFList []string
}

var _ Packet = (*UnSubscribe)(nil)

func NewUnSubscribe() *UnSubscribe {
	p := &UnSubscribe{}
	p.ResetProps()
	p.TFList = make([]string , 0)
	return p
}

func (this *UnSubscribe) Unpack(rdata []byte) error {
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
	for restLen > 0 {
		// topic filter
		tf, err := ReadUTF8String(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Error parsing topic filter: %s", err))
			return CodeUnspecifiedError
		}
		this.TFList = append(this.TFList, tf)
		restLen = r.Len()
	}
	if len(this.TFList) == 0 {
		return CodeProtocolError
	} 
	return nil
}

func (this *UnSubscribe) Pack() ([]byte, error) {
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

	// topic filter list
	for _, tf := range this.TFList {
		// topic filter
		err = WriteString(buff, tf)
		if err != nil {
			slog.Error(fmt.Sprintf("Error encoding topic filter: %s", err))
			return nil, err
		}
	}

	return buff.Bytes(), nil
}
