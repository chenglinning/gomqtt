package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"log"
	"time"
	"crypto/sha512"
	"github.com/BurntSushi/toml"
)

type License struct {
	Verification    bool
	MaxConnPerNode  int
	MaxNodeNum      int
	Expired         bool
	EndDate         string
}

var vkPem = []byte(`-----BEGIN PUBLIC KEY-----
MHYwEAYHKoZIzj0CAQYFK4EEACIDYgAEV+wbumx7p1adMJufek101ZGnzgZ0Zhec
5ho/QXbIbLmUCggCN57mEXxyFS6nYfgOq1a7z7rdkeZ05wDO7tYA+hSlBliMXtMY
H6iOHZcLxWfaBxsQTYOEgmFk1a23n7CH
-----END PUBLIC KEY-----
`)

func sha384Hash(data []byte) []byte {
	h := sha512.Sum384(data)
	return h[:]
}

func loadTomlConfig(path string) (map[string]interface{}, error) {
	var cfg map[string]interface{}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func parseISODate(s string) (time.Time, error) {
	// 先尝试带时区的严格格式（这些本身自带时区信息）
	tzLayouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
	}
	for _, layout := range tzLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}

	// 无时区格式：按本地时区解释（对齐 Python naive datetime 的 .timestamp() 行为）
	localLayouts := []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	var lastErr error
	for _, layout := range localLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		} else {
			lastErr = err
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse date %q: %w", s, lastErr)
}

func licenseVerify() (*License, error) {
	cfgDict, err := loadTomlConfig("./license-der2.toml")
	if err != nil {
		return nil, err
	}

	e, ok := cfgDict["FreemqttPlus"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("missing FreemqttPlus section")
	}

	getStr := func(k string) string {
		v, _ := e[k].(string)
		return v
	}
	getInt := func(k string) int {
		switch v := e[k].(type) {
		case int64:
			return int(v)
		case int:
			return v
		case float64:
			return int(v)
		}
		return 0
	}

	lic1 := getStr("Statement1")
	lic2 := getStr("Statement2")
	lic3 := getStr("Statement3")
	lic4 := getStr("Statement4")

	license := &License{}
	license.Verification = false
	license.MaxConnPerNode = getInt("MaxConnPerNode")
	license.MaxNodeNum = getInt("MaxNodeNum")
	license.EndDate = getStr("EndDate")

	// Parse EndDate (ISO 8601)
//	_timestamp, err := time.Parse(time.RFC3339, getStr("EndDate"))
	_timestamp, err := parseISODate(getStr("EndDate"))

	if err != nil {
		// try parsing without timezone (as Python fromisoformat handles many forms)
		_timestamp, err = time.Parse("2006-01-02T15:04:05", getStr("EndDate"))
		if err != nil {
			return nil, err
		}
	}

	datastr := fmt.Sprintf(
		"FreeMQTTPlus(%s:%s:%s:%d:%d:%s:%s:%s:%s:%s:%s:%s)",
		getStr("Type"),
		getStr("User"),
		getStr("UserEmail"),
		getInt("MaxNodeNum"),
		getInt("MaxConnPerNode"),
		getStr("SignDate"),
		getStr("EndDate"),
		getStr("SignBy"),
		lic1, lic2, lic3, lic4,
	)
	bdata := []byte(datastr)

	// Parse public key from PEM
	block, _ := pem.Decode(vkPem)
	if block == nil {
		return nil, fmt.Errorf("failed to decode PEM block")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	ecdsaPub, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("not an ECDSA public key")
	}

	signature, err := base64.StdEncoding.DecodeString(getStr("Signature"))
	if err != nil {
		return nil, err
	}

	// ecdsa.VerifyASN1 expects ASN.1 DER encoded signature.
	// The python ecdsa library's verify() also expects DER-encoded signatures.
	if ecdsa.VerifyASN1(ecdsaPub, sha384Hash(bdata), signature) {
		license.Verification = true
	} else {
		log.Printf("signature verification failed")
	}
	nowTimestamp := time.Now()
	if _timestamp.Before(nowTimestamp) {
		license.Expired = true
	}
	return license, nil
}

func main() {
	license, err := licenseVerify()
	fmt.Println(fmt.Sprintf("err: %v", err))
	fmt.Println(fmt.Sprintf("licens: %v", license))
}