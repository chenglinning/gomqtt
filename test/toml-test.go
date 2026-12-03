package main

import (
	"fmt"
	"log"
	"os"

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

func main() {
	// 从文件加载
	var cfg Config
	if _, err := toml.DecodeFile("./config.toml", &cfg); err != nil {
		log.Fatalf("解析 TOML 失败: %v", err)
	}

	// 或者从字符串解析（示例演示）
	// if _, err := toml.Decode(tomlData, &cfg); err != nil { ... }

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
