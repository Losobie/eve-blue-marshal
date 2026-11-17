package bluemarshal

import (
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"math"
	"math/big"
	"unicode/utf8"
)

// EncodeOptions selects the wire version and optional Adler-32 checksum.
// Both versions are understood by EVE. Version 0 uses a trailing reference map.
type EncodeOptions struct {
	Version  byte
	Checksum bool
}

// Encode writes version 1 with a checksum by default. At most one options value
// may be supplied. Object construction records are serialized without execution.
// Repeated pointers are preserved as shared references; cycles are rejected.
func Encode(v *Value, options ...EncodeOptions) ([]byte, error) {
	o := EncodeOptions{Version: 1, Checksum: true}
	if len(options) > 1 {
		return nil, fmt.Errorf("expected at most one EncodeOptions")
	}
	if len(options) == 1 {
		o = options[0]
	}
	if o.Version > 1 {
		return nil, fmt.Errorf("unsupported marshal version %d", o.Version)
	}
	w := writer{version: o.Version, seen: make(map[*Value]int), active: make(map[*Value]bool)}
	if o.Version == 0 {
		w.buf = []byte{TY_SIGNATURE, 0, 0, 0, 0}
	} else {
		w.buf = []byte{TY_SIGNATURE2, 1}
	}
	crc := -1
	if o.Checksum {
		w.buf = append(w.buf, TY_CRC_CHECK, 0, 0, 0, 0)
		crc = len(w.buf) - 4
	}
	if err := w.value(v, 0); err != nil {
		return nil, err
	}
	if o.Version == 0 {
		binary.LittleEndian.PutUint32(w.buf[1:], uint32(len(w.seen)))
		for i := 1; i <= len(w.seen); i++ {
			w.buf = binary.LittleEndian.AppendUint32(w.buf, uint32(i))
		}
	}
	if len(w.buf) > MaxFileSize {
		return nil, fmt.Errorf("marshal file exceeds %d bytes", MaxFileSize)
	}
	if crc >= 0 {
		binary.LittleEndian.PutUint32(w.buf[crc:], adler32.Checksum(w.buf[crc+4:]))
	}
	return w.buf, nil
}

type writer struct {
	buf     []byte
	version byte
	nodes   int
	seen    map[*Value]int
	active  map[*Value]bool
}

func (w *writer) length(n int) {
	if n < 255 {
		w.buf = append(w.buf, byte(n))
	} else {
		w.buf = append(w.buf, 255)
		w.buf = binary.LittleEndian.AppendUint32(w.buf, uint32(n))
	}
}
func (w *writer) text(s string) { w.length(len(s)); w.buf = append(w.buf, s...) }
func (w *writer) value(v *Value, depth int) error {
	if v == nil {
		return fmt.Errorf("missing marshal value")
	}
	if depth > 256 || w.nodes >= maxNodes {
		return fmt.Errorf("marshal nesting or object limit exceeded")
	}
	if len(w.buf) > MaxFileSize || len(v.Text) > MaxFileSize {
		return fmt.Errorf("marshal size limit exceeded")
	}
	if w.active[v] {
		return fmt.Errorf("cyclic marshal value")
	}
	w.nodes++
	tag := v.Kind
	switch tag {
	case TY_BUFFER, TY_GLOBAL, TY_LONG, TY_TUPLE, TY_LIST, TY_DICT, TY_INSTANCE, TY_REDUCE, TY_NEWOBJ:
		if i, ok := w.seen[v]; ok {
			w.buf = append(w.buf, TY_REFERENCE)
			if w.version == 0 {
				i++
			}
			w.length(i)
			return nil
		}
		w.seen[v] = len(w.seen)
		tag |= TY_SHAREDFLAG
	}
	w.active[v] = true
	defer delete(w.active, v)
	child := func(x *Value) error { return w.value(x, depth+1) }
	switch v.Kind {
	case TY_NONE, TY_TRUE, TY_FALSE:
		w.buf = append(w.buf, tag)
	case TY_INT64:
		n := v.Int
		switch {
		case n == -1:
			w.buf = append(w.buf, TY_INT_N1)
		case n == 0:
			w.buf = append(w.buf, TY_INT_0)
		case n == 1:
			w.buf = append(w.buf, TY_INT_1)
		case n >= -128 && n <= 127:
			w.buf = append(w.buf, TY_INT8, byte(n))
		case n >= -32768 && n <= 32767:
			w.buf = append(w.buf, TY_INT16)
			w.buf = binary.LittleEndian.AppendUint16(w.buf, uint16(n))
		case n >= math.MinInt32 && n <= math.MaxInt32:
			w.buf = append(w.buf, TY_INT32)
			w.buf = binary.LittleEndian.AppendUint32(w.buf, uint32(n))
		default:
			w.buf = append(w.buf, TY_INT64)
			w.buf = binary.LittleEndian.AppendUint64(w.buf, uint64(n))
		}
	case TY_FLOAT:
		if math.Float64bits(v.Float) == 0 {
			w.buf = append(w.buf, TY_FLOAT_0)
		} else {
			w.buf = append(w.buf, TY_FLOAT)
			w.buf = binary.LittleEndian.AppendUint64(w.buf, math.Float64bits(v.Float))
		}
	case TY_LONG:
		n, ok := new(big.Int).SetString(v.Text, 10)
		if !ok {
			return fmt.Errorf("invalid long integer %q", v.Text)
		}
		size := 0
		if n.Sign() != 0 {
			size = (n.BitLen() + 8) / 8
		}
		if n.Sign() < 0 {
			n.Add(n, new(big.Int).Lsh(big.NewInt(1), uint(size*8)))
		}
		b := make([]byte, size)
		n.FillBytes(b)
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}
		w.buf = append(w.buf, tag)
		w.length(len(b))
		w.buf = append(w.buf, b...)
	case TY_BUFFER, TY_UTF8, TY_GLOBAL:
		if v.Kind != TY_BUFFER && !utf8.ValidString(v.Text) {
			return fmt.Errorf("invalid UTF-8")
		}
		w.buf = append(w.buf, tag)
		w.text(v.Text)
	case TY_TUPLE, TY_LIST:
		if len(v.Items) > maxNodes {
			return fmt.Errorf("container size limit exceeded")
		}
		w.buf = append(w.buf, tag)
		w.length(len(v.Items))
		for _, x := range v.Items {
			if err := child(x); err != nil {
				return err
			}
		}
	case TY_DICT:
		if len(v.Pairs) > maxNodes/2 {
			return fmt.Errorf("dictionary size limit exceeded")
		}
		w.buf = append(w.buf, tag)
		w.length(len(v.Pairs))
		for _, p := range v.Pairs {
			if err := child(p.Value); err != nil {
				return err
			}
			if err := child(p.Key); err != nil {
				return err
			}
		}
	case TY_INSTANCE, TY_CALLBACK:
		count := 1
		if v.Kind == TY_INSTANCE {
			count = 2
		}
		if len(v.Items) != count {
			return fmt.Errorf("invalid object shape for tag %d", v.Kind)
		}
		if v.Kind == TY_INSTANCE {
			if _, ok := v.Items[0].StringValue(); !ok {
				return fmt.Errorf("instance class is not a string")
			}
		}
		w.buf = append(w.buf, tag)
		for _, x := range v.Items {
			if err := child(x); err != nil {
				return err
			}
		}
	case TY_REDUCE, TY_NEWOBJ:
		min := 2
		if v.Kind == TY_NEWOBJ {
			min = 1
		}
		if len(v.Items) == 0 || v.Items[0] == nil || v.Items[0].Kind != TY_TUPLE || len(v.Items[0].Items) < min || len(v.Items[0].Items) > min+1 {
			return fmt.Errorf("invalid object payload")
		}
		w.buf = append(w.buf, tag)
		for _, x := range v.Items {
			if err := child(x); err != nil {
				return err
			}
		}
		w.buf = append(w.buf, TY_MARK)
		for _, p := range v.Pairs {
			if err := child(p.Key); err != nil {
				return err
			}
			if err := child(p.Value); err != nil {
				return err
			}
		}
		w.buf = append(w.buf, TY_MARK)
	default:
		return fmt.Errorf("unsupported marshal value type %d", v.Kind)
	}
	return nil
}
