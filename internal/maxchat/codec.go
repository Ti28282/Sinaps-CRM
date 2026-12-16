package maxchat

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/pierrec/lz4/v4"
	"github.com/vmihailenco/msgpack/v5"
)

// Web MAX v10 encodes large integers as MessagePack extension 1 containing an integer.
type long int64

var malformed = errors.New("неизвестный формат пакета MAX")

func init() {
	msgpack.RegisterExtEncoder(1, long(0), func(_ *msgpack.Encoder, v reflect.Value) ([]byte, error) { return msgpack.Marshal(v.Int()) })
	msgpack.RegisterExtDecoder(1, long(0), func(d *msgpack.Decoder, v reflect.Value, n int) error {
		if n < 1 || n > 9 {
			return malformed
		}
		data := make([]byte, n)
		if err := d.ReadFull(data); err != nil {
			return err
		}
		x, err := msgpack.NewDecoder(bytes.NewReader(data)).DecodeInt64()
		v.SetInt(x)
		return err
	})
}

var be = binary.BigEndian

func packet(seq, op int, p args) ([]byte, error) {
	b, err := msgpack.Marshal(p)
	if err != nil || len(b) > 0xffffff {
		return nil, malformed
	}
	h := make([]byte, 10)
	h[0] = 10
	be.PutUint16(h[2:], uint16(seq))
	be.PutUint16(h[4:], uint16(op))
	be.PutUint32(h[6:], uint32(len(b)))
	return append(h, b...), nil
}

// Participant maps can have numeric keys. Preserve IDs exactly when projecting onto DTOs.
func readMap(d *msgpack.Decoder) (any, error) {
	n, err := d.DecodeMapLen()
	if err != nil {
		return nil, err
	}
	m := args{}
	for i := 0; i < n; i++ {
		k, err := d.DecodeInterface()
		if err != nil {
			return nil, err
		}
		x, err := d.DecodeInterface()
		if err != nil {
			return nil, err
		}
		m[fmt.Sprint(k)] = x
	}
	return m, nil
}

func unpack(b []byte) ([]byte, error) {
	if len(b) < 10 || b[0] != 10 || int(be.Uint32(b[6:])&0xffffff) != len(b)-10 {
		return nil, malformed
	}
	data := b[10:]
	if b[6] != 0 {
		size := len(data) * int(b[6])
		if size > 32<<20 {
			return nil, malformed
		}
		buf := make([]byte, size)
		n, err := lz4.UncompressBlock(data, buf)
		if err != nil || n == 0 {
			return nil, malformed
		}
		data = buf[:n]
	}
	if len(data) == 0 {
		return []byte("{}"), nil
	}
	d := msgpack.NewDecoder(bytes.NewReader(data))
	d.SetMapDecoder(readMap)
	p, err := d.DecodeInterface()
	if err != nil {
		return nil, malformed
	}
	return json.Marshal(p)
}
