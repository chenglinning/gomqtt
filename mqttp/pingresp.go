package mqttp

type PingResp struct {
	Header
}

var _ Packet = (*PingResp)(nil)

func NewPingResp() *PingResp {
	p := &PingResp{Header: Header{ptype:PINGRESP}}
	p.ParseFlags(PINGRESP.DefaultFlags())
	p.ResetProps()
	return p
}

func (this *PingResp) Unpack(rdata []byte) error {
	return nil
}

func (this *PingResp) Pack() ([]byte, error) {
	return []byte{}, nil
}
