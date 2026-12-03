package mqttp

import (
	"log/slog"
	"fmt"
	"io"
	"bytes"
	"errors"
)

// PropertyID id as per [MQTT-2.2.2]
type PropertyID = uint32

// StringPair user defined properties
type StringPair struct {
	k string
	v string
}

// PropertyError encodes property error
type PropertyError int
type MQTT_uint8 = uint8
type MQTT_uint16 = uint16
type MQTT_uint32 = uint32
type MQTT_vuint32 uint32

type MQTT_utf8str = string
type MQTT_utf8pair = StringPair
type MQTT_binary = []byte

type PropertySet struct {
	PropMap map[PropertyID]any
	SubIDList []MQTT_vuint32
	UserPPList []*StringPair
} 

const (
	One_Byte               byte = iota
	Two_Byte_Integer
	Four_Byte_Integer
	Variable_Byte_Integer
	UTF8_String
	UTF8_String_Pair
	Binary_Data
)

const (
	Payload_Format_Indicator        		= PropertyID (0x01)
	Message_Expiry_Interval         		= PropertyID (0x02)
	Content_Type                    		= PropertyID (0x03)
	Response_Topic                  		= PropertyID (0x08)
	Correlation_Data                		= PropertyID (0x09)
	Subscription_Identifier         		= PropertyID (0x0B)
	Session_Expiry_Interval		            = PropertyID (0x11)
	Assigned_Client_Identifier              = PropertyID (0x12)
	Server_Keep_Alive                       = PropertyID (0x13)
	Authentication_Method                   = PropertyID (0x15)
	Authentication_Data                     = PropertyID (0x16)
	Request_Problem_Information             = PropertyID (0x17)
	Will_Delay_Interval                     = PropertyID (0x18)
	Request_Response_Information            = PropertyID (0x19)
	Response_Information                    = PropertyID (0x1A)
	Server_Reference                        = PropertyID (0x1C)
	Reason_String                           = PropertyID (0x1F)
	Receive_Maximum                         = PropertyID (0x21)
	Topic_Alias_Maximum                     = PropertyID (0x22)
	Topic_Alias                             = PropertyID (0x23)
	Maximum_QoS                             = PropertyID (0x24)
	Retain_Available                        = PropertyID (0x25)
	User_Property                           = PropertyID (0x26)
	Maximum_Packet_Size                     = PropertyID (0x27)
	Wildcard_Subscription_Available         = PropertyID (0x28)
	Subscription_Identifier_Available       = PropertyID (0x29)
	Shared_Subscription_Available           = PropertyID (0x2A)
)

var propertyTypeMap = map[PropertyID] byte {
	Payload_Format_Indicator:			One_Byte,
	Message_Expiry_Interval:            Four_Byte_Integer,
	Content_Type:                    	UTF8_String,
	Response_Topic:                  	UTF8_String,
	Correlation_Data:                	Binary_Data,
	Subscription_Identifier:         	Variable_Byte_Integer,
	Session_Expiry_Interval:		    Four_Byte_Integer,
	Assigned_Client_Identifier:         UTF8_String,
	Server_Keep_Alive:                  Two_Byte_Integer,
	Authentication_Method:              UTF8_String,
	Authentication_Data:                Binary_Data,
	Request_Problem_Information:        One_Byte,
	Will_Delay_Interval:                Four_Byte_Integer,
	Request_Response_Information:       One_Byte,
	Response_Information:               UTF8_String,
	Server_Reference:                   UTF8_String,
	Reason_String:                      UTF8_String,
	Receive_Maximum:                    Two_Byte_Integer,
	Topic_Alias_Maximum:                Two_Byte_Integer,
	Topic_Alias:                        Two_Byte_Integer,
	Maximum_QoS:                        One_Byte,
	Retain_Available:                   One_Byte,
	User_Property:                      UTF8_String_Pair,
	Maximum_Packet_Size:                Four_Byte_Integer,
	Wildcard_Subscription_Available:    One_Byte,
	Subscription_Identifier_Available:  One_Byte,
	Shared_Subscription_Available:      One_Byte,
}


// nolint: golint
const (
	ErrPropertyNotFound PropertyError = iota
	ErrPropertyInvalidID
	ErrPropertyPacketTypeMismatch
	ErrPropertyTypeMismatch
	ErrPropertyDuplicate
	ErrPropertyUnsupported
	ErrPropertyWrongType
)


// Error description
func (e PropertyError) Error() string {
	switch e {
	case ErrPropertyNotFound:
		return "property: id not found"
	case ErrPropertyInvalidID:
		return "property: id is invalid"
	case ErrPropertyPacketTypeMismatch:
		return "property: packet type does not match id"
	case ErrPropertyTypeMismatch:
		return "property: value type does not match id"
	case ErrPropertyDuplicate:
		return "property: duplicate of id not allowed"
	case ErrPropertyUnsupported:
		return "property: value type is unsupported"
	case ErrPropertyWrongType:
		return "property: value type differs from expected"
	default:
		return "property: unknown error"
	}
}


// propertyAllowedMessageTypes properties and their supported packets type.
// bool flag indicates either duplicate allowed or not
var propertyAllowedMessageTypes = map[PropertyID]map[PKType]bool{
	Payload_Format_Indicator:            {PUBLISH: false, WILLPP: false},
	Message_Expiry_Interval:             {PUBLISH: false, WILLPP: false},
	Content_Type:                        {PUBLISH: false, WILLPP: false},
	Response_Topic:                      {PUBLISH: false, WILLPP: false},
	Correlation_Data:                    {PUBLISH: false, WILLPP: false},
	Subscription_Identifier:             {PUBLISH: true, SUBSCRIBE: false},
	Session_Expiry_Interval:             {CONNECT: false, CONNACK: false, DISCONNECT: false},
	Assigned_Client_Identifier:          {CONNACK: false},
	Server_Keep_Alive:                   {CONNACK: false},
	Authentication_Method:               {CONNECT: false, CONNACK: false, AUTH: false},
	Authentication_Data:                 {CONNECT: false, CONNACK: false, AUTH: false},
	Request_Problem_Information:         {CONNECT: false},
	Will_Delay_Interval:                 {WILLPP: false}, // it is only for Will message
	Request_Response_Information:        {CONNECT: false},
	Response_Information:                {CONNACK: false},
	Server_Reference:                    {CONNACK: false, DISCONNECT: false},

	Reason_String:               { CONNACK: false, PUBACK: false, PUBREC: false, PUBREL: false, 
		                           PUBCOMP: false, SUBACK: false,  UNSUBACK: false, DISCONNECT: false, AUTH: false },

	Receive_Maximum:             {CONNECT: false, CONNACK: false},
	Topic_Alias_Maximum:         {CONNECT: false, CONNACK: false},
	Topic_Alias:                 {PUBLISH: false},
	Maximum_QoS:                 {CONNACK: false},
	Retain_Available:            {CONNACK: false},
	User_Property:               { CONNECT: true,  CONNACK: true, PUBLISH: true, PUBACK: true, PUBREC: true, PUBREL: true, PUBCOMP: true, 
		                           SUBSCRIBE: true,SUBACK: true, UNSUBSCRIBE: true,	UNSUBACK: true, DISCONNECT: true, AUTH: true, WILLPP: true },

	Maximum_Packet_Size:                 {CONNECT: false, CONNACK: false},
	Wildcard_Subscription_Available:     {CONNACK: false},
	Subscription_Identifier_Available:   {CONNACK: false},
	Shared_Subscription_Available:       {CONNACK: false},
}

func NewStringPair(k string, v string) *StringPair {
	return &StringPair{k:k,	v:v}
}

// DupAllowed check if property id allows keys duplication
func MultiAllowedProperty(ppid PropertyID, t PKType) bool {
	if d, ok := propertyAllowedMessageTypes[ppid]; ok {
		return d[t]
	}
	return false
}

// IsValid check if property id is valid spec value
func IsValidProperty(ppid PropertyID) bool {
	_, ok := propertyTypeMap[ppid]
	return ok
}

// Get Property data type
func GetPropertyType(ppid PropertyID) (byte, error) {
	if t, ok := propertyTypeMap[ppid]; ok {
		return t, nil
	}
	return 0, errors.New(fmt.Sprintf("Invalid Property ID: 0x%04X", ppid))
}

// Get Property data lenght
func GetPropertyLength(pptype byte, val any) int {
	var pplen int
	switch pptype {
	case One_Byte:
		pplen = 1
	case Two_Byte_Integer:
		pplen = 2
	case Four_Byte_Integer:
		pplen = 4
	case Variable_Byte_Integer:
		pplen = VLen(val.(MQTT_vuint32))
	case UTF8_String:
		pplen = (2 + len(val.(string)))
	case UTF8_String_Pair:
		pplen = (4 + len(val.(*StringPair).k) + len(val.(*StringPair).v))
	case Binary_Data:
		pplen = (2 + len(val.([]byte)))
    }
	return pplen
}

// IsValidPacketType check either property id can be used for given packet type
func IsValidPacketType4Prop(ppid PropertyID, t PKType) bool {
	mT, ok := propertyAllowedMessageTypes[ppid]
	if !ok {
		return false
	}
	if _, ok = mT[t]; ok {
		return true
	}
	return false
}

// reset PropertySet
func (this *PropertySet) Reset() {
	this.PropMap = make(map[PropertyID]any)
	this.SubIDList = make([]MQTT_vuint32, 0, 3)
	this.UserPPList = make([]*StringPair, 0, 3)
}

// Set property value
func (this *PropertySet) SetProperty(t PKType, id PropertyID , val any) error {
	if mT, ok := propertyAllowedMessageTypes[id]; !ok {
		return ErrPropertyInvalidID
	} else if _, ok = mT[t]; !ok {
		return CodeProtocolError
	}
	dup := MultiAllowedProperty(id, t)
	if dup {
		if id == Subscription_Identifier {
			if subid, ok := val.(MQTT_vuint32); ok {
				this.SubIDList = append(this.SubIDList, subid)
			} else {
				slog.Error(fmt.Sprintf("Invalid type for SubID"))
				return CodeProtocolError
			}
		} else if id == User_Property {
			if sp, ok := val.(*MQTT_utf8pair); ok {
				this.UserPPList = append(this.UserPPList, sp)
			} else {
				slog.Error(fmt.Sprintf("Invalid type for User_Property"))
				return CodeProtocolError
			}
		}
	} else {
		if _, ok := this.PropMap[id]; ok {
			return CodeProtocolError
		}
		this.PropMap[id] = val
	}
	return nil
}

// Get property value
func (this *PropertySet) GetProperty(id PropertyID) any {
	if v, ok := this.PropMap[id]; ok {
		return v
	} 
	return nil
}

// Get user prop list
func (this *PropertySet) GetUserPropertyList() []*StringPair {
	return this.UserPPList
}

// Get subid list
func (this *PropertySet) GetSubIdList() []MQTT_vuint32 {
	return this.SubIDList
}

// Delete property value
func (this *PropertySet) DeleteProperty(id PropertyID) {
	delete(this.PropMap, id)
}

func (this *PropertySet) UnpackProps(r io.Reader, t PKType) error {
	this.Reset()

	ulen, err := ReadUvarint(r)
	if err != nil {
		slog.Error(fmt.Sprintf("Error parsing properties lenght. Error:%v", err))
		return ErrMalformedStream
	}
	propLen := int(ulen)
	for propLen > 0 {
		ppid, err := ReadUvarint(r)
		if err != nil {
			slog.Error("Error parsing property ID")
			return err
		}
		if !IsValidPacketType4Prop(PropertyID(ppid), t) {
			slog.Error(fmt.Sprintf("Invalid PropertyID: 0x%04X Packet type: 0x%02X", ppid, t))
			return ErrMalformedStream
		}

		propLen -= VLen(ppid)

		pptype, err := GetPropertyType(PropertyID(ppid))

		if err != nil {
			slog.Error(fmt.Sprintf("Invalid Property pptype of PropertyID : 0x%04X Packet type: 0x%02X", ppid, t))
			return err
		}

		val, err := ReadPropVal(r, pptype)

		if err != nil {
			slog.Error(fmt.Sprintf("Error read property value (pptye: 0x%02x)", pptype))
			return err
		}

		err = this.SetProperty(t, PropertyID(ppid), val)
		if err != nil {
			slog.Error(err.Error())
			return err
		}
		propLen -= GetPropertyLength(pptype, val)
	}
	return nil
}

func ReadPropVal(r io.Reader, pptype byte) (any, error) {
	var v any 
	var err error
	switch pptype {
	case One_Byte:
		v, err = ReadByte(r)
	case Two_Byte_Integer:
		v, err = ReadUint16(r)
	case Four_Byte_Integer:
		v, err = ReadUint32(r)
	case Variable_Byte_Integer:
		v, err = ReadUvarint(r)
	case UTF8_String:
		v, err = ReadSting(r)
	case UTF8_String_Pair:
		v, err = ReadStingPair(r)
	case Binary_Data:
		v, err = ReadBinaryData(r)
	default:
		v, err = nil, errors.New("Invalid property data type")
	}
	return v, err
}

func (this *PropertySet) PackProps(t PKType) []byte {
	wbuff := bytes.NewBuffer([]byte{})
    // slog.Debug(fmt.Sprintf("##### PackProps len(this.props)=%d", len(this.PropMap)))
	for id, v := range this.PropMap {
		err := WriteProp(wbuff, id, v)
		if err != nil {
			return nil
		}
	}
	if t == PUBLISH {
		for _, v := range this.SubIDList {
			err := WriteProp(wbuff, Subscription_Identifier, v)
			if err != nil {
				return nil
			}
		}
	}
	for _, v := range this.UserPPList {
		err := WriteProp(wbuff, User_Property, v)
		if err != nil {
			return nil
		}
	}
	return wbuff.Bytes()
}

func WriteProp(w io.Writer, id PropertyID, v any) error {
	// write property ID 
	err := WriteUvarint(w, id)
	if err != nil {
		return err
	}
	switch concrete := v.(type) {
		case MQTT_uint8:
			err = WriteByte(w, concrete)
		case MQTT_uint16:
			err = WriteUint16(w, concrete)
		case MQTT_uint32:
			err = WriteUint32(w, concrete)
		case MQTT_vuint32:
			err = WriteUvarint(w, uint32(concrete))
		case MQTT_utf8str:
			err = WriteString(w, concrete)
		case *MQTT_utf8pair:
			err = WriteStringPair(w, concrete)
		case MQTT_binary:
			err = WriteBinaryData(w, concrete)
		default:
			err = errors.New("Invalid property data type")
	}
	return err
}
