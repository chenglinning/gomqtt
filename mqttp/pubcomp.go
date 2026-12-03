package mqttp

import (
	"log/slog"
	"bytes"
	"fmt"
)

type PubComp struct {
	Header
	rcode  ReasonCode
}

var _ Packet = (*PubComp)(nil)

func NewPubComp(ver byte, pid PacketID, rcode ReasonCode) *PubComp {
	p := &PubComp{Header:Header{version:ver, ptype:PUBCOMP, pid:pid}, rcode:rcode}
	p.ParseFlags(PUBCOMP.DefaultFlags())
	p.ResetProps()
	return p
}

func (this *PubComp) Unpack(rdata []byte) error {
	r := bytes.NewBuffer(rdata)
	// packet id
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
	remLen := len(rdata)
	if remLen == 2 {
		return nil
	}

	if this.GetVersion() == MQTT50 {
		// reason code
		rcode, err := ReadByte(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Error parsing pubcomp reason code: %s", err))
			return ErrMalformedStream
		}
		reason_code := ReasonCode(rcode)
		if reason_code.IsValidForType(PUBCOMP) {
			this.rcode = reason_code
		} else {
			slog.Error(fmt.Sprintf("Invalid pubrec reason code: 0x%02X", rcode))
			return ErrMalformedStream
		}
		// property
		if remLen < 4 {
			return nil
		}
		err = this.ReadProps(r)
		if err != nil {
			slog.Error(fmt.Sprintf("Failed reading properties: %s", err))
			return ErrMalformedStream
		}
	}
	return nil
}

func (this *PubComp) Pack() ([]byte, error) {
	buff := bytes.NewBuffer([]byte{})
	// packet id
	err := WriteUint16(buff, this.GetPacketID())
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding packet id: %s", err))
		return nil, err
	}
	// reason code
	err = WriteByte(buff, this.rcode.Value())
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
