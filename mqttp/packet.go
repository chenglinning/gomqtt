package mqttp

import (
	"log/slog"
	"fmt"
	"io"
	"bytes"
)

const (
	// maxFixedHeaderLength int    = 5
	maxRemainingLength int32 = (256 * 1024 * 1024) - 1 // 256 MB
)
const (
	//  maskHeaderType  byte = 0xF0
	//  maskHeaderFlags byte = 0x0F
	//  maskHeaderFlagQoS
	maskConnAckSessionPresent byte = 0x01
)

type Packet interface {
	// Type returns the Packet MQTT version 
	GetVersion() byte
	SetVersion(v byte)
	GetType() PKType
	
	Pack() ([]byte, error)
	Unpack(rdata []byte) error
	
	GetFixedHeaderFirstByte() byte
	ParseFlags(flags byte) 

	ResetProps()
	ResetWillProps()

	WriteProps(io.Writer) error
	ReadProps(io.Reader) error

	WriteWillProps(io.Writer) error
	ReadWillProps(io.Reader) error

	SetProperty(id PropertyID , val any) error
    GetProperty(id PropertyID) any

	GetPacketSize() int
    SetPacketSize(psize int)
	GetUserPropertyList()[]*StringPair
    GetSubIdList()[]MQTT_vuint32
}

func NewPacket(v byte, t PKType, flags byte) (Packet, error) {
	var p Packet
	switch t {
	case CONNECT:
		p = &Connect{Header: Header{version: v, ptype:t}}
		p.ResetWillProps()
	case CONNACK:
		p = &ConnAck{Header: Header{version: v, ptype:t}}
	case PUBLISH:
		p = &Publish{Header: Header{version: v, ptype:t}}
	case PUBACK:
		p = &PubAck{Header: Header{version: v, ptype:t}}
	case PUBREC:
		p = &PubRec{Header: Header{version: v, ptype:t}}
	case PUBREL:
		p = &PubRel{Header: Header{version: v, ptype:t}}
	case PUBCOMP:
		p = &PubComp{Header: Header{version: v, ptype:t}}
	case SUBSCRIBE:
		p = &Subscribe{Header: Header{version: v, ptype:t}}
	case SUBACK:
		p = &SubAck{Header: Header{version: v, ptype:t}}
	case UNSUBSCRIBE:
		p = &UnSubscribe{Header: Header{version: v, ptype:t}}
	case UNSUBACK:
		p = &UnSubAck{Header: Header{version: v, ptype:t}}
	case PINGREQ:
		p = &PingReq{Header: Header{version: v, ptype:t}}
	case PINGRESP:
		p = &PingResp{Header: Header{version: v, ptype:t}}
	case DISCONNECT:
		p = &Disconnect{Header: Header{version: v, ptype:t}}

	default:
		return nil, ErrInvalidMessageType
	}

	if t != PUBLISH {
		dflags := t.DefaultFlags()
		if flags != dflags {
			return nil, ErrMalformedStream
		}
	} 

	p.ParseFlags(flags)
    p.ResetProps()
	return p, nil
}

// ReadPacket takes an instance of an io.Reader (such as net.Conn) and attempts
// to read an MQTT packet from the stream. It returns a Packet
// representing the decoded MQTT packet and an error. One of these returns will
// always be nil, a nil Packet indicating an error occurred.
func ReadPacket(r io.Reader, version byte) (Packet, error) {
	buffer := make([]byte, 1)
	_, err := io.ReadFull(r, buffer)
	
	if err != nil {
		slog.Error(err.Error())
		return nil, CodeMalformedPacket
	}

	pktype := PKType((buffer[0] & maskType) >> 4)
	flags :=  buffer[0] & maskFlags

	remLen, err := ReadUvarint(r)
	if err != nil {
		slog.Error(err.Error())
		return nil, CodeMalformedPacket
	}

	pkt, err := NewPacket(version, pktype, flags)

	if err != nil {
		slog.Error(err.Error())
		return nil, err
	}
	psize := 1 + VLen(remLen) + int(remLen)
	pkt.SetPacketSize(psize)

	rdata := make([]byte, remLen)
	n, err := io.ReadFull(r, rdata)
	if err != nil {
		slog.Error(err.Error())
		return nil, CodeMalformedPacket
	}
	if n != int(remLen) {
		slog.Error("failed to read remained data")
		return nil, CodeMalformedPacket
	}

	err = pkt.Unpack(rdata)

	return pkt, err
}

func WritePacket(w io.Writer, pkt Packet) error {
	data, err := pkt.Pack()
	if err != nil {
		return err
	}

	// fixed header 1th byte
	fh := pkt.GetFixedHeaderFirstByte()
	err = WriteByte(w, fh)
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding fixed header: %s", err))
		return err
	}

	// fixed remaining lenght field
	remlen := len(data)
	err = WriteUvarint(w, uint32(remlen))
	if err != nil {
		slog.Error(fmt.Sprintf("Error encoding remianing lenght: %s", err))
		return err
	}
	
	// data
	_, err = w.Write(data)
	return err
}
/*
func PackFullPublish(p *mqttp.Publish) []byte {
	var buf bytes.Buffer
	w := io.Writer(&buf)
	p.SetVersion(s.protocol_version)
	err := mqttp.WritePacket(w, p)
	if err != nil {
		return nil
	}
	return buf.Bytes()
}
*/
func PackFullPacket(p Packet) []byte {
	var buf bytes.Buffer
	w := io.Writer(&buf)
	err := WritePacket(w, p)
	if err != nil {
		return nil
	}
	return buf.Bytes()
}

func UnpackFullPacket(buf []byte) Packet {
	r := bytes.NewBuffer(buf)
	p, err := ReadPacket(r, MQTT50)
	if err != nil {
		slog.Error(fmt.Sprintf("UnpackFullPacket error: %v", err))
		return nil
	}
	return p
}
