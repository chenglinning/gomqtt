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

func licenseVerify() (*License, error) {
	cfgDict, err := loadTomlConfig("./conf.d/license.toml")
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
	_timestamp, err := time.Parse(time.RFC3339, getStr("EndDate"))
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