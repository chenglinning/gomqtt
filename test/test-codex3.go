package main

import (
    "fmt"
    "github.com/ugorji/go/codec"
)

type Person struct {
    Name string
    Age  int
}

func CodecEncode(data any) []byte {
    var mh codec.MsgpackHandle
//	mh.RawToString = true
    var buf []byte
    enc := codec.NewEncoderBytes(&buf, &mh)
    err := enc.Encode(data)
    if err != nil {
       return nil
    }
	return buf
}

func CodecDecode(data []byte, p any) error {
    var mh codec.MsgpackHandle
//	mh.RawToString = true
	dec := codec.NewDecoderBytes(data, &mh)
	return dec.Decode(p)
}

func main() {
    p := Person{Name: "Alice", Age: 30}
	buf := CodecEncode(&p)
    fmt.Printf("Encoded bytes: %v\n", buf)

    // 解码
    var p2 Person
    err := CodecDecode(buf, &p2)
	if err != nil {
	    fmt.Printf("Decoded error: %v\n", err)
	} else {
	    fmt.Printf("Decoded: %+v\n", p2)
	}

    data := map[string]string{
		"topic1": "client1"  ,
		"topic2": "client2"  ,
		"topic3": "client3"  ,
	}
	buf2 := CodecEncode(data)
    fmt.Printf("Encoded buf2: %v\n", buf2)

	dec_data := make(map[string]string)
    err = CodecDecode(buf2, &dec_data)
	if err != nil {
	    fmt.Printf("Decoded error: %v\n", err)
	} else {
	    fmt.Printf("Decoded map: %+v\n", dec_data)
	}
	for k, v := range dec_data {
	    fmt.Printf("k: %s  v: %s\n", k, v)
	}
}