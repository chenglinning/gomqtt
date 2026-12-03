package mqttp

import (
	"log/slog"
	"bytes"
	"fmt"
)

type Auth struct {
	Header
	rcodes []ReasonCode
	rcode  ReasonCode
}

var _ Packet = (*Auth)(nil)

func NewAuth() *Auth {
	p := &Auth{}
	p.ResetProps()
	return p
}

func (this *Auth) Unpack(rdata []byte) error {
	r := bytes.NewBuffer(rdata)
	// reason code
	rcode, err := ReadByte(r)
	if err != nil {
		slog.Error(fmt.Sprintf("Error parsing connack reason code: %s", err))
		return ErrMalformedStream
	}
	reason_code := ReasonCode(rcode)
	if reason_code.IsValidForType(AUTH) {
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

func (this *Auth) Pack() ([]byte, error) {
	buff := bytes.NewBuffer([]byte{})
	// reason code
	for _, rc := range this.rcodes {
    
		err := WriteByte(buff, rc.Value())
		if err != nil {
			slog.Error(fmt.Sprintf("Error encoding reason code: %s", err))
			return nil, err
		}
	}
	// property
	if this.GetVersion()==MQTT50 {
		ppbytes := this.propset.PackProps(this.GetType())
		// propertiy len
		plen := len(ppbytes)
		err := WriteUvarint(buff, uint32(plen))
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
