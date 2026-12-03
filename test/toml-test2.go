package main

import (
	"fmt"
	"log"
	"os"
	"bytes"
	"github.com/BurntSushi/toml"
)

// Common 对应 [common] 段
type Common struct {
	Secret               string `toml:"secret"`
	MaximumTopicLevel    int    `toml:"maximum_topic_level"`
	PubSysStatInterval   int    `toml:"pub_sys_stat_interval"`
	ProxyProtocol        bool   `toml:"proxy_protocol"`
	TCPPort              int    `toml:"tcp_port"`
	WSPort               int    `toml:"ws_port"`
}

// Properties 对应 [properties] 段（MQTT 5.0 属性）
type Properties struct {
	SessionExpiryInterval          int    `toml:"session_expiry_interval"`
	MessageExpiryInterval          int    `toml:"message_expiry_interval"`
	ReceiveMaximum                 int    `toml:"receive_maximum"`
	MaximumPacketSize              int    `toml:"maximum_packet_size"`
	MaximumQoS                     int    `toml:"maximum_qos"`
	RetainAvailable                bool   `toml:"retain_available"`
	TopicAliasMaximum              int    `toml:"topic_alias_maximum"`
	WildcardSubscriptionAvailable  bool   `toml:"wildcard_subscription_available"`
	SubscriptionIdentifiersAvailable bool `toml:"subscription_identifiers_available"`
	SharedSubscriptionAvailable    bool   `toml:"shared_subscription_available"`
	ServerKeepAlive                int    `toml:"server_keep_alive"`
	ResponseInformation            string `toml:"response_information"`
}

// ANodeItem 对应 [anode].list 中的每一项
type ANodeItem struct {
	NodeID  string `toml:"nodeid"`
	Address string `toml:"address"`
	TCPPort int    `toml:"tcp_port"`
	WSPort  int    `toml:"ws_port"`
}

type ANode struct {
	List []ANodeItem `toml:"list"`
}

// BNodeItem 对应 [bnode].list 中的每一项（无 ws_port，改用 port）
type BNodeItem struct {
	NodeID  string `toml:"nodeid"`
	Address string `toml:"address"`
	Port    int    `toml:"port"`
}

type BNode struct {
	List []BNodeItem `toml:"list"`
}

// Config 总配置结构
type Config struct {
	Common     Common     `toml:"common"`
	Properties Properties `toml:"properties"`
	ANode      ANode      `toml:"anode"`
	BNode      BNode      `toml:"bnode"`
}

const tomlData = `
[common]
secret = "F593BDE387F7530CF0F35CC2DB763F755AB770E779C0FD0C3AB018E7439E2A3D"
maximum_topic_level = 6
pub_sys_stat_interval = 15
proxy_protocol = false
tcp_port = 1883
ws_port = 1080

[properties]
session_expiry_interval = 7200
message_expiry_interval = 7200
receive_maximum = 1024
maximum_packet_size = 2097152
maximum_qos = 2
retain_available = true
topic_alias_maximum = 64
wildcard_subscription_available = true
subscription_identifiers_available = true
shared_subscription_available = true
server_keep_alive = 60
response_information = "Welcome to FreeMQTT Broker."

[anode]
list = [ 
    { nodeid='A1', address='fmq-a1', tcp_port=1883, ws_port=1080 },
    { nodeid='A2', address='fmq-a2', tcp_port=1883, ws_port=1080 },
    { nodeid='A3', address='fmq-a3', tcp_port=1883, ws_port=1080 },
]

[bnode]
list = [ 
    { nodeid='B1', address='fmq-b1', port=9200},
    { nodeid='B2', address='fmq-b2', port=9200},
]
`

func main() {
	var cfg Config
	data, err := os.ReadFile("config.toml")
	if err != nil {
		log.Fatal(err)
	}

	// 显式去掉 UTF-8 BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	if _, err := toml.Decode(string(data), &cfg); err != nil {
		log.Fatal(err)
	} 
	/*
	if _, err := toml.DecodeFile("config.toml", &cfg); err != nil {
		fmt.Println(err)
		return
	} 
	*/

	// ... 使用 cfg
	fmt.Printf("Common: %+v\n", cfg.Common)
	fmt.Printf("Properties: %+v\n", cfg.Properties)
	fmt.Println("A 集群节点:")
	for _, n := range cfg.ANode.List {
		fmt.Printf("  nodeid=%s address=%s tcp=%d ws=%d\n",
			n.NodeID, n.Address, n.TCPPort, n.WSPort)
	}

	fmt.Println("B 集群节点:")
	for _, n := range cfg.BNode.List {
		fmt.Printf("  nodeid=%s address=%s port=%d\n",
			n.NodeID, n.Address, n.Port)
	}

	// 校验 secret 是否为 64 位十六进制
	if len(cfg.Common.Secret) != 64 {
		fmt.Fprintln(os.Stderr, "警告: secret 长度不是 64 位")
	}

}