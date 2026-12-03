package main

import (
    "fmt"
    "github.com/ugorji/go/codec"
)

type Person struct {
    Name string
    Age  int
}

func main() {
    var mh codec.MsgpackHandle
    p := Person{Name: "Alice", Age: 30}

    // 编码
    var b []byte
    enc := codec.NewEncoderBytes(&b, &mh)
    err := enc.Encode(p)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Encoded bytes: %v\n", b)

    // 解码
    var p2 Person
    dec := codec.NewDecoderBytes(b, &mh)
    err = dec.Decode(&p2)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Decoded: %+v\n", p2)
}