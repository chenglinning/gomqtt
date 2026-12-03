package mqttp

type PingReq struct {
	Header
}

var _ Packet = (*PingReq)(nil)

func NewPingReq() *PingReq {
	p := &PingReq{Header: Header{ptype:PINGREQ}}
	p.ParseFlags(PINGREQ.DefaultFlags())
	p.ResetProps()
	return p
}

func (this *PingReq) Unpack(rdata []byte) error {
	return nil
}

func (this *PingReq) Pack() ([]byte, error) {
	return []byte{}, nil
}
