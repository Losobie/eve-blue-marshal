package main

import (
	"bytes"
	bm "eve-blue-marshal"
	"os"
	"reflect"
	"testing"
)

func TestConversionOptions(t *testing.T) {
	data, e := os.ReadFile("../../testdata/formations.dat")
	if e != nil {
		t.Fatal(e)
	}
	for _, d := range []string{"-d", "-decode", "--decode"} {
		for _, enc := range []string{"-e", "-encode", "--encode"} {
			var j, out bytes.Buffer
			if e := run([]string{d, "-o", "-", "-"}, bytes.NewReader(data), &j, &bytes.Buffer{}); e != nil {
				t.Fatal(e)
			}
			edited := bytes.ReplaceAll(j.Bytes(), []byte("Drifter:"), []byte("Edited:"))
			if bytes.Equal(edited, j.Bytes()) {
				t.Fatal("no formation to edit")
			}
			if e := run([]string{enc, "-o", "-", "-"}, bytes.NewReader(edited), &out, &bytes.Buffer{}); e != nil {
				t.Fatal(e)
			}
			root, e := bm.Decode(out.Bytes())
			if e != nil {
				t.Fatal(e)
			}
			actual, e := bm.ToJSON(root)
			if e != nil {
				t.Fatal(e)
			}
			expected, e := bm.FromJSON(edited)
			if e != nil {
				t.Fatal(e)
			}
			want, e := bm.ToJSON(expected)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatal("round trip changed fields")
			}
		}
	}
	for _, args := range [][]string{{"-d", "-e", "-"}, {"-e", "-plain", "-output", "-", "-"}, {"inspect", "-"}, {"-e", "-"}} {
		if e := run(args, bytes.NewReader(data), &bytes.Buffer{}, &bytes.Buffer{}); e == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
