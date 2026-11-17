package bluemarshal

import (
	"bytes"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestEncodeSettings(t *testing.T) {
	for _, name := range []string{"formations", "empty"} {
		data, err := os.ReadFile("testdata/" + name + ".dat")
		if err != nil {
			t.Fatal(err)
		}
		root, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		want, err := ToJSON(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, version := range []byte{0, 1} {
			for _, crc := range []bool{false, true} {
				out, err := Encode(root, EncodeOptions{Version: version, Checksum: crc})
				if err != nil {
					t.Fatal(err)
				}
				got, err := Decode(out)
				if err != nil {
					t.Fatal(err)
				}
				actual, err := ToJSON(got)
				if err != nil || !reflect.DeepEqual(want, actual) {
					t.Fatalf("v%d checksum %v round trip: %v", version, crc, err)
				}
				if crc {
					out[len(out)-1] ^= 1
					if _, err := Decode(out); err == nil {
						t.Fatal("corrupt checksum accepted")
					}
				}
			}
		}
	}
}

func TestEncodeShared(t *testing.T) {
	x := &Value{Kind: TY_LIST, Items: []*Value{{Kind: TY_BUFFER, Text: "shared"}}}
	root := &Value{Kind: TY_TUPLE, Items: []*Value{x, x}}
	for _, v := range []byte{0, 1} {
		b, err := Encode(root, EncodeOptions{Version: v, Checksum: true})
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if got.Items[0] != got.Items[1] {
			t.Fatal("shared identity lost")
		}
	}
	x.Items = append(x.Items, x)
	if _, err := Encode(root); err == nil {
		t.Fatal("cycle accepted")
	}
}

// These bytes follow WriteStream::WriteInteger, signed little endian numbers,
// and value-before-key dictionary order, independently of our reader.
func TestEncodeWire(t *testing.T) {
	for _, tt := range []struct {
		v       *Value
		payload []byte
	}{
		{&Value{Kind: TY_DICT, Pairs: []Pair{{&Value{Kind: TY_INT64, Int: 2}, &Value{Kind: TY_TRUE}}}}, []byte{TY_DICT | TY_SHAREDFLAG, 1, TY_TRUE, TY_INT8, 2}},
		{&Value{Kind: TY_UTF8, Text: "🚀"}, []byte{TY_UTF8, 4, 0xf0, 0x9f, 0x9a, 0x80}},
		{&Value{Kind: TY_LONG, Text: "128"}, []byte{TY_LONG | TY_SHAREDFLAG, 2, 128, 0}},
		{&Value{Kind: TY_LONG, Text: "-129"}, []byte{TY_LONG | TY_SHAREDFLAG, 2, 127, 255}},
	} {
		b, err := Encode(tt.v, EncodeOptions{Version: 1})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b[2:], tt.payload) {
			t.Fatalf("wire = %v, want %v", b[2:], tt.payload)
		}
	}
}
func TestEncodeNumbers(t *testing.T) {
	for _, n := range []int64{math.MinInt64, -32769, -32768, -129, -128, -1, 0, 1, 127, 128, 32767, 32768, math.MaxInt64} {
		b, err := Encode(&Value{Kind: TY_INT64, Int: n})
		if err != nil {
			t.Fatal(err)
		}
		v, err := Decode(b)
		if err != nil || v.Int != n {
			t.Fatalf("%d: %v", n, err)
		}
	}
	for _, s := range []string{"0", "127", "128", "255", "256", "-1", "-128", "-129", "999999999999999999999999999999999"} {
		b, err := Encode(&Value{Kind: TY_LONG, Text: s})
		if err != nil {
			t.Fatal(err)
		}
		v, err := Decode(b)
		if err != nil || v.Text != s {
			t.Fatalf("%s: %v", s, err)
		}
	}
	b, err := Encode(&Value{Kind: TY_FLOAT, Float: math.Copysign(0, -1)})
	if err != nil {
		t.Fatal(err)
	}
	v, err := Decode(b)
	if err != nil || !math.Signbit(v.Float) {
		t.Fatal("negative zero lost")
	}
}
func TestEncodeRejectsInvalid(t *testing.T) {
	for _, v := range []*Value{nil, {Kind: TY_LONG, Text: "bad"}, {Kind: TY_UTF8, Text: "\xff"}, {Kind: TY_INSTANCE}, {Kind: TY_REDUCE}, {Kind: TY_DBROW}} {
		if _, err := Encode(v); err == nil {
			t.Fatalf("accepted %+v", v)
		}
	}
}
