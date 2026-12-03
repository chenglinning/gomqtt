package main
import (
	"fmt"
	"os"
	"bytes"
	"log/slog"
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

func LoadConf(path string, conf *Config) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		slog.Error(fmt.Sprintf("read configure path:%s error:%v", path, err))
		return false
	}
	// 显式去掉 UTF-8 BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if _, err := toml.Decode(string(data), conf); err != nil {
		slog.Error(fmt.Sprintf("decode configure path:%s error:%v", path, err))
		return false
	} 
	HEX_KEY = conf.Common.Secret[:32]
	HEX_IV = conf.Common.Secret[32:]
	return true
}
