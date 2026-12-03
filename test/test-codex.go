package main

import (
	"fmt"
	"log"

	"github.com/ugorji/go/codec"
)

func main() {
	// 1. 创建并配置 BincHandle
	var bh codec.BincHandle

	// 准备要编码的数据（切片与 Map）
	data := map[string]interface{}{
		"tags":   []string{"go", "codec", "binc"},
		"counts": []int{1, 2, 3},
	}

	// 2. 编码：使用 NewEncoderBytes 将数据编码为 Binc 格式的字节切片
	var encodedBytes []byte
	enc := codec.NewEncoderBytes(&encodedBytes, &bh)
	if err := enc.Encode(data); err != nil {
		log.Fatal("编码失败:", err)
	}
	fmt.Printf("Binc 编码后字节长度: %d\n", len(encodedBytes))

	// 3. 解码：从字节切片解码回 map
	var decodedData map[string]interface{}
	dec := codec.NewDecoderBytes(encodedBytes, &bh)
	if err := dec.Decode(&decodedData); err != nil {
		log.Fatal("解码失败:", err)
	}

	fmt.Printf("解码结果: %+v\n", decodedData)
}