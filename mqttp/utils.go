package mqttp

import (
	"encoding/binary"
	"errors"
	"strings"
	"fmt"
	"log/slog"
	"io"
	"io/ioutil"
	"unicode/utf8"
    "github.com/ugorji/go/codec"
)

const (
	MAX_UINT uint32 = 268435455
)

func ReadUvarint(r io.Reader) (MQTT_vuint32, error) {
	var b byte = 0
	var x MQTT_vuint32 = 0
	var bits uint32 = 0
	buff := make([]byte, 1)
	for true {
		_, err := io.ReadFull(r, buff)
		if err != nil {
			return 0, err
		}
		b = buff[0]
		x |= MQTT_vuint32(b & 0x7f) << bits
		if (b & 0x80) == 0 {
			return x, nil
		}
		bits += 7
		if bits > 21 {
			break
		}
	}
	return 0, errors.New("uvarint32 overflow")
}

func ReadByte(r io.Reader) (byte, error) {
	buff := make([]byte, 1)
	_, err := io.ReadFull(r, buff)
	if err != nil {
		return 0, err
	}
	return buff[0], nil
 }

 func WriteByte(w io.Writer, v byte) error {
	buff := []byte{v}
	_, err := w.Write(buff)
	return err
}

 func ReadUint16(r io.Reader) (uint16, error) {
	buff := make([]byte, 2)
	_, err := io.ReadFull(r, buff)
	if err != nil {
		return 0, err
	}
	v := binary.BigEndian.Uint16(buff)
	return v, nil
 }

 func WriteUint16(w io.Writer, v uint16) error {
	buff := make([]byte, 2)
	binary.BigEndian.PutUint16(buff, v)
	_, err := w.Write(buff)
	return err
}
 
 func ReadUint32(r io.Reader) (uint32, error) {
	buff := make([]byte, 4)
	_, err := io.ReadFull(r, buff)
	if err != nil {
		return 0, err
	}
	v := binary.BigEndian.Uint32(buff)
	return v, nil
 }

 func WriteUint32(w io.Writer, v uint32) error {
	buff := make([]byte, 4)
	binary.BigEndian.PutUint32(buff, v)
	_, err := w.Write(buff)
	return err
}

 func ReadSting(r io.Reader) (string, error) {
	n, err := ReadUint16(r)
	if err != nil {
		return "", err
	}
	buff := make([]byte, n)
	_, err = io.ReadFull(r, buff)
	if err != nil {
		return string(""), err
	}

	return string(buff), nil
 }

 func WriteString(w io.Writer, v string) error {
	buff := []byte(v)
	n := (len(buff))
	err := WriteUint16(w, uint16(n))
	if err != nil {
		return err
	}
	_, err = w.Write(buff)
	return err
}

func ReadStingPair(r io.Reader) (*StringPair, error) {
	key, err := ReadSting(r)
	if err != nil {
		return &StringPair{}, err
	}
	val, err := ReadSting(r)
	if err != nil {
		return &StringPair{}, err
	}
	return &StringPair{k:key, v:val}, nil
 }

 func WriteStringPair(w io.Writer, sp *StringPair) error {
	err := WriteString(w, sp.k)
	if err != nil {
		return err
	}
	err = WriteString(w, sp.v)
	if err != nil {
		return err
	}
	return nil
}

func WriteUvarint(w io.Writer, n uint32) error {
	buff := make([]byte, 8)
	if n > MAX_UINT {
    	return errors.New("uvarint32 overflow > 268435455")
	}
	m := binary.PutUvarint(buff, uint64(n))
	m, err := w.Write(buff[:m])
	return err
}

func ReadUTF8String(r io.Reader) (string, error) {
	n, err := ReadUint16(r)
	if err != nil {
		return string(""), err
	}

	if n == 0 {
		return string(""), nil
	}

	buff := make([]byte, n)
	_, err = io.ReadFull(r, buff)
	if err != nil {
		return string(""), err
	}

	if !utf8.Valid(buff) || !BasicUTFRegexp.Match(buff) {
		slog.Debug(fmt.Sprintf("invalid utf8 buff: %v", buff))
		return string(""), errors.New("Invalid UTF8 encode")
	}
	return string(buff), nil
 }

 func WriteUTF8String(w io.Writer, s string) error {
	buff := []byte(s)
	if !utf8.Valid(buff) || !BasicUTFRegexp.Match(buff) {
		return errors.New("Invalid UTF8 encode")
	}
	n := (len(buff))
	err := WriteUint16(w, uint16(n))
	if err != nil {
		return err
	}
	_, err = w.Write(buff)
	return err
}

func ReadBinaryData(r io.Reader) ([]byte, error) {
	n, err := ReadUint16(r)
	if err != nil {
		return nil, err
	}
	buff := make([]byte, n)
	_, err = io.ReadFull(r, buff)
	if err != nil {
		return nil, err
	}
	return buff, nil
 }

 func WriteBinaryData(w io.Writer, buff []byte) error {
	n := (len(buff))
	err := WriteUint16(w, uint16(n))
	if err != nil {
		return err
	}
	_, err = w.Write(buff)
	return err
}

func BoolToByte(b bool) byte {
	switch b {
	case true:
		return 0x01
	default:
		return 0x00
	}
}

func VLen(u MQTT_vuint32) int {
	if u < 128 {
		return 1
	} 
	if u < 16384 {
		return 2
	} 
	if u < 2097152 {
		return 3
	} 
	if u < 268435456 {
		return 4
	}
	return 0
}

func ReadRestData(r io.Reader) ([]byte, error) {
	rest_data, err := ioutil.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return rest_data, nil
 }

// getTFListBacktrack 用回溯法生成 topic filter 列表
// 结果集合与原算法一致，但输出顺序可能不同。
func GetTFListBacktrack(topic string) []string {
	var li []string
	elist := strings.Split(topic, "/")
	n := len(elist)

	// 原算法第一条总是原始 topic
	li = append(li, topic)

	// cur 是当前正在构造的切片（共享、可恢复）
	cur := make([]string, n)
	copy(cur, elist)

	// 回溯：枚举每个位置选择 "保持原样" 或 "+"
	// 与原递归的语义对应：对每个 pos，输出两种模式
	var dfs func(pos int)
	dfs = func(pos int) {
		if pos >= n {
			return
		}

		// —— 对应原逻辑：tl1 = cur 且 tl1[pos] = '+' ——
		// 输出：把 pos 替换为 '+' 后的完整 topic
		orig := cur[pos] // 保存现场，用于回溯
		cur[pos] = "+"
		li = append(li, strings.Join(cur, "/"))
		// 输出：截断到 pos 后加 '#'
		// 即 cur[0:pos] + "#"，这里 cur[0:pos] 是当前状态
		tlx := make([]string, pos, pos+1)
		copy(tlx, cur[:pos])
		tlx = append(tlx, "#")
		li = append(li, strings.Join(tlx, "/"))

		// —— 分支 1：沿 tl0 继续（pos 保持原值），即下面直接递归 pos+1 前不替换 ——
		// 先沿 tl0 深入（cur[pos] 恢复为 orig）
		cur[pos] = orig
		dfs(pos + 1)

		// —— 分支 2：沿 tl1 继续（cur[pos] = '+'），再深入 ——
		cur[pos] = "+"
		dfs(pos + 1)

		// 恢复现场
		cur[pos] = orig
	}

	dfs(0)
	return li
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
