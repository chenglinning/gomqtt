package mqttp

import (
//	"regexp"
	"unicode/utf8"
)

type Topic = string
type TopicFilter = string
type ClientID = string
type ShareName = string

type PacketID = uint16
type TopicAlias = uint16

type PKType byte

const PRONAME string = "MQTT"
const (
	TBD 	byte = 0
	MQTT311 byte = 4
	MQTT50  byte = 5
)
const (
	QoS0 ReasonCode = 0
	QoS1 ReasonCode = 1
	QoS2 ReasonCode = 2
)

const (
	RESERVED PKType = iota
	CONNECT
	CONNACK
	PUBLISH
	PUBACK
	PUBREC
	PUBREL
	PUBCOMP
	SUBSCRIBE
	SUBACK
	UNSUBSCRIBE
	UNSUBACK
	PINGREQ
	PINGRESP
	DISCONNECT
	AUTH
	WILLPP
)

// PacketNames maps the constants for each of the MQTT packet types
// to a string representation of their name.
var PacketNames = map[PKType]string{
	0:  "RESERVED",
	1:  "CONNECT",
	2:  "CONNACK",
	3:  "PUBLISH",
	4:  "PUBACK",
	5:  "PUBREC",
	6:  "PUBREL",
	7:  "PUBCOMP",
	8:  "SUBSCRIBE",
	9:  "SUBACK",
	10: "UNSUBSCRIBE",
	11: "UNSUBACK",
	12: "PINGREQ",
	13: "PINGRESP",
	14: "DISCONNECT",
	15: "AUTH",
	16: "WILLPP",
}


var typeDefaultFlags = [AUTH + 1]byte {
	0, // RESERVED
	0, // CONNECT
	0, // CONNACK
	0, // PUBLISH
	0, // PUBACK
	0, // PUBREC
	2, // PUBREL
	0, // PUBCOMP
	2, // SUBSCRIBE
	0, // SUBACK
	2, // UNSUBSCRIBE
	0, // UNSUBACK
	0, // PINGREQ
	0, // PINGRESP
	0, // DISCONNECT
	0, // AUTH
}

func (t PKType) Name() string {
	if t > AUTH {
		return "UNKNOWN"
	}
	return PacketNames[t]
}

func (t PKType) ToByte() byte {
	return byte(t)
}

// DefaultFlags returns the default flag values for the message type, as defined by the MQTT spec.
func (t PKType) DefaultFlags() byte {
	if t > AUTH {
		return 0
	}
	return typeDefaultFlags[t]
}

func IsValidUTF(b []byte) bool {
	return utf8.Valid(b) && BasicUTFRegexp.Match(b)
}

func IsValidString(s string) bool {
	return utf8.ValidString(s) && BasicUTFRegexp.MatchString(s)
}

func IsValidTopic(s string) bool {
	return utf8.ValidString(s) && BasicUTFRegexp.MatchString(s) && TopicPublishRegexp.MatchString(s)
}

/*
type SubOps = byte

// QoS quality of service
func (s SubOps) QoS() byte {
	return byte(s) & maskSubscriptionQoS
}

// Raw just return byte
func (s SubOps) ToByte() byte {
	return byte(s)
}

// NL No Local option
// V5.0 ONLY
func (s SubOps) NL() bool {
	return (byte(s) & maskSubscriptionNL) != 0
}

// V5.0 ONLY
func (s SubOps) RAP() bool {
	return (byte(s) & maskSubscriptionRAP) != 0
}

// V5.0 ONLY
func (s SubOps) RetainHandling() byte {
	return (byte(s) & maskSubscriptionRetainHandling) >> 4
}
*/
