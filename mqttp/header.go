package mqttp

import (
	"errors"
	"fmt"
	"io"
)

// FixedHeader is a struct to hold the decoded information from
// the fixed header of an MQTT ControlPacket
type Header struct {
	version    byte
	ptype 	   PKType
	pid		   uint16
	dup        bool
	qos        byte
	retain     bool
	packet_size int
//	remLen	   int32
	propset      *PropertySet
	willpropset  *PropertySet

}

func(h *Header) GetWillPropset() *PropertySet {
	return h.willpropset
}

func(h *Header) GetPacketSize() int {
	return h.packet_size
}

func(h *Header) SetPacketSize(psize int) {
	h.packet_size = psize
}

// Type returns the Packet Type 
func (h *Header) GetType() PKType {
	return h.ptype
}

// Set the Packet Type 
func (h *Header) SetType(t PKType) {
	h.ptype = t
}

// Type returns the Packet ID
func (h *Header) GetPacketID() uint16 {
	return h.pid
}

// Set the Packet ID 
func (h *Header) SetPacketID(id uint16) {
	h.pid = id
}

// Type returns the Packet MQTT version 
func (h *Header) GetVersion() byte {
	return h.version
}

// Set the Packet MQTT Version 
func (h *Header) SetVersion(v byte) {
	h.version = v
}

// Type returns the Packet Dup 
func (h *Header) IsDup() bool {
	return h.dup
}

// Set the Packet Dup 
func (h *Header) SetDup(b bool) {
	h.dup = b
}

// Type returns the Packet QoS 
func (h *Header) GetQoS() byte {
	return h.qos
}

// Set the Packet QoS 
func (h *Header) SetQoS(q byte) {
	h.qos = q
}

// Type returns the Packet Retain flag
func (h *Header) IsRetain() bool {
	return h.retain
}

// Set the Packet Retain flag 
func (h *Header) SetRetain(b bool) {
	h.retain = b
}

// Type returns the Packet fixed header flags byte
func (h *Header) GetFixedHeaderFirstByte() byte {
	return (h.ptype.ToByte()<<4 | BoolToByte(h.dup)<<3 | h.qos<<1 | BoolToByte(h.retain))
}

// Parse the Packet fixed header flags byte
func (h *Header) ParseFlags(flags byte) {
	h.dup = flags & maskDup > 0
	h.qos = flags & maskQos >> 1
	h.retain = flags & maskRetain > 0
}

// Reset Properties
func (h *Header) ResetProps() {
	h.propset = &PropertySet{ PropMap:make(map[PropertyID]any), SubIDList:make([]MQTT_vuint32, 0, 3), UserPPList:make([]*StringPair, 0, 3) }
}

func (h *Header) SetProps(pps *PropertySet) {
	h.propset = pps
}

// Reset Will Properties
func (h *Header) ResetWillProps() {
//	h.willpropset = &PropertySet{ props: make(PropertyMap) }
	h.willpropset = &PropertySet{ PropMap: make(map[PropertyID]any), SubIDList: make([]MQTT_vuint32, 0, 3), UserPPList: make([]*StringPair, 0, 3) }
}

// Pack Props 
func (h *Header) WriteProps(w io.Writer) error {
	packBytes := h.PackProps()
	if packBytes == nil {
		return errors.New(fmt.Sprintf("There is no property (packet type: 0x%d)", h.ptype))
	}

	pplen := len(packBytes)
	// write property lenght
	err := WriteUvarint(w, uint32(pplen))
	if err != nil {
		return err
	}

	// write property payload
	_, err = w.Write(packBytes)

	return err
}

// Pack Will Props 
func (h *Header) WriteWillProps(w io.Writer) error {
	packBytes := h.willpropset.PackProps(WILLPP)
	if packBytes == nil {
		return errors.New(fmt.Sprintf("There is no property (packet type: 0x%d)", h.ptype))
	}
	pplen := len(packBytes)
	// write property lenght
	err := WriteUvarint(w, uint32(pplen))
	if err != nil {
		return err
	}

	// write property payload
	_, err = w.Write(packBytes)

	return err

}

// Unpack Props
func (h *Header) ReadProps(r io.Reader) error {
	h.ResetProps()
	err := h.propset.UnpackProps(r, h.ptype) 
	return err
}

func (h *Header) PackProps() []byte {
	return h.propset.PackProps(h.ptype)
}

// Unpack Will Props
func (h *Header) ReadWillProps(r io.Reader) error {
	h.ResetWillProps()
	err := h.willpropset.UnpackProps(r, WILLPP) 
	return err
}

func (h *Header) SubOpsValid(ops byte) bool {
	if h.version == MQTT311 {
		return ops & maskSubscriptionReservedV3 < 3
	}
	if ops & maskSubscriptionReservedV5 > 0 {
		return false
	}
	if ops & maskSubscriptionQoS == 3 {
		return false
	}
	if (ops & maskSubscriptionRetainHandling>>4) == 3 {
		return false
	}
    return true
}

func (h *Header) GetProperty(id PropertyID) any {
	return h.propset.GetProperty(id)
}

// Set property value
func (h *Header) SetProperty(id PropertyID , val any) error {
	return h.propset.SetProperty(h.ptype ,id, val)
}

// Delete property value
func (h *Header) DeleteProperty(id PropertyID) {
	h.propset.DeleteProperty(id)
}

func (h *Header) GetUserPropertyList() []*StringPair {
	return h.propset.GetUserPropertyList()
}

func (h *Header)GetSubIdList() []MQTT_vuint32 {
	return h.propset.GetSubIdList()
}

//var _ Packet = (*Header)(nil)
