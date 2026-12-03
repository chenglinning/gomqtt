package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// HEX_KEY 和 HEX_IV 需要从你的配置中读取，这里以变量形式提供
// 注意：长度必须为 32 个十六进制字符（即 16 字节的 AES key/iv）
var (
	HEX_KEY = "" // aConf.common.secret[:32]
	HEX_IV  = "" // aConf.common.secret[-32:]
)

// pkcs7Pad 对应 Crypto.Util.Padding.pad
func pkcs7Pad(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	padText := make([]byte, padding)
	for i := range padText {
		padText[i] = byte(padding)
	}
	return append(data, padText...)
}

// pkcs7Unpad 对应 Crypto.Util.Padding.unpad
func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	length := len(data)
	if length == 0 {
		return nil, fmt.Errorf("invalid padding size")
	}
	unpadding := int(data[length-1])
	if unpadding > blockSize || unpadding == 0 || unpadding > length {
		return nil, fmt.Errorf("invalid padding")
	}
	// 校验所有 padding 字节
	for _, b := range data[length-unpadding:] {
		if int(b) != unpadding {
			return nil, fmt.Errorf("invalid padding")
		}
	}
	return data[:length-unpadding], nil
}

// randomNonce 生成 4 字节随机数的 hex 字符串（8 个字符）
func randomNonce() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// md5Hex8 计算 md5 并取前 8 个字符
func md5Hex8(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:8]
}

// aesCBCEncrypt 使用 AES-CBC 加密并做 PKCS7 padding，返回 base64
func aesCBCEncrypt(plaintext string) (string, error) {
	key, err := hex.DecodeString(HEX_KEY)
	if err != nil {
		return "", err
	}
	iv, err := hex.DecodeString(HEX_IV)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plaintext), aes.BlockSize)
	ct := make([]byte, len(padded))
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(ct, padded)
	return base64.StdEncoding.EncodeToString(ct), nil
}

// aesCBCDecrypt 解密 base64 编码的 AES-CBC 密文，并去除 PKCS7 padding
func aesCBCDecrypt(token string) (string, error) {
	key, err := hex.DecodeString(HEX_KEY)
	if err != nil {
		return "", err
	}
	iv, err := hex.DecodeString(HEX_IV)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	ct, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return "", err
	}
	if len(ct)%aes.BlockSize != 0 || len(ct) == 0 {
		return "", fmt.Errorf("invalid ciphertext length")
	}
	pt := make([]byte, len(ct))
	mode := cipher.NewCBCDecrypter(block, iv)
	mode.CryptBlocks(pt, ct)
	unpadded, err := pkcs7Unpad(pt, aes.BlockSize)
	if err != nil {
		return "", err
	}
	return string(unpadded), nil
}

// SignToken 对应 Python 的 signToken
func SignToken(appid string) (string, error) {
	nonce, err := randomNonce()
	if err != nil {
		return "", err
	}
	data0 := appid + nonce
	hexHash := md5Hex8(data0)
	data2 := fmt.Sprintf("%s:%s:%s", appid, nonce, hexHash)
	return aesCBCEncrypt(data2)
}

// VerifyToken 对应 Python 的 verifyToken，失败返回空字符串
func VerifyToken(token string) (string, error) {
	pt, err := aesCBCDecrypt(token)
	if err != nil {
		return "", err
	}

	invalid_err := fmt.Errorf("invalid token: %s", token)
	parts := strings.Split(pt, ":")
	if len(parts) != 3 {
		return "", invalid_err
	}

	appid, nonce, sig := parts[0], parts[1], parts[2]
	data0 := appid + nonce
	hexHash := md5Hex8(data0)
	if sig == hexHash {
		return appid, nil
	}
	
	return "", invalid_err
}

// SignToken2 对应 Python 的 signToken2
func SignToken2(appid, utype string) (string, error) {
	nonce, err := randomNonce()
	if err != nil {
		return "", err
	}
	data0 := appid + utype + nonce
	hexHash := md5Hex8(data0)
	data2 := fmt.Sprintf("%s:%s:%s:%s", appid, utype, nonce, hexHash)
	return aesCBCEncrypt(data2)
}

// VerifyToken2 对应 Python 的 verifyToken2
// 成功返回 (appid, utype, nonce, sig, true)，失败返回 ("", "", "", "", false)
func VerifyToken2(token string) (string, string, string, string, bool) {
	pt, err := aesCBCDecrypt(token)
	if err != nil {
		return "", "", "", "", false
	}
	parts := strings.Split(pt, ":")
	if len(parts) != 4 {
		return "", "", "", "", false
	}
	appid, utype, nonce, sig := parts[0], parts[1], parts[2], parts[3]
	data0 := appid + utype + nonce
	hexHash := md5Hex8(data0)
	if sig == hexHash {
		return appid, utype, nonce, sig, true
	}
	return "", "", "", "", false
}