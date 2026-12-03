package mqttp

import (
	"log/slog"
	"bytes"
	"fmt"
)

type Disconnect struct {
	Header
	rcode	     ReasonCode
}

var _ Packet = (*Disconnect)(nil)

func NewDisconnect(version byte) *Disconnect {
	p := &Disconnect{Header: Header{version: version, ptype:DISCONNECT}}
	p.ResetProps()
	return p
}

func (this *Disconnect) SetReasonCode(rcode ReasonCode) {
	this.rcode = rcode
}

func (this *Disconnect) GetReasonCode() ReasonCode {
	return this.rcode 
}

func (this *Disconnect) Unpack(rdata []byte) error {
	if len(rdata)==0 {
		return nil
	} else if this.GetVersion()==MQTT311 {
		slog.Error("Error parsing disconnect error: version(4) and data len > 0")
		return ErrMalformedStream
	}
	r := bytes.NewBuffer(rdata)
	// reason code
	rcode, err := ReadByte(r)
	if err != nil {
		slog.Error(fmt.Sprintf("Error parsing disconnect reason code: %s", err))
		return ErrMalformedStream
	}

	reason_code := ReasonCode(rcode)
	if reason_code.IsValidForType(DISCONNECT) {
		this.rcode = reason_code
	} else {
		slog.Error(fmt.Sprintf("Invalid connack reason code: 0x%02X", rcode))
		return ErrMalformedStream
	}

	if this.GetVersion() == MQTT50 {
		// property
		err = this.ReadProps(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Failed reading properties: %s", err))
			return ErrMalformedStream
		}
	}

	return nil
}

func (this *Disconnect) Pack() ([]byte, error) {
	buff := bytes.NewBuffer([]byte{})
	// reason code
	err := WriteByte(buff, this.rcode.Value())
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding reason code: %s", err))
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

	return buff.Bytes(), nil
}
