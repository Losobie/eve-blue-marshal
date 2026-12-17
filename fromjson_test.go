package bluemarshal

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestTypedJSONImport(t *testing.T) {
	for _, name := range []string{"formations", "empty"} {
		b, e := os.ReadFile("testdata/" + name + ".dat")
		if e != nil {
			t.Fatal(e)
		}
		root, e := Decode(b)
		if e != nil {
			t.Fatal(e)
		}
		j, e := ToJSON(root)
		if e != nil {
			t.Fatal(e)
		}
		data, e := json.Marshal(j)
		if e != nil {
			t.Fatal(e)
		}
		v, e := FromJSON(data)
		if e != nil {
			t.Fatal(e)
		}
		out, e := Encode(v)
		if e != nil {
			t.Fatal(e)
		}
		v, e = Decode(out)
		if e != nil {
			t.Fatal(e)
		}
		got, e := ToJSON(v)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(j, got) {
			t.Fatal("typed JSON changed")
		}
	}
}
func TestTypedJSONNumbersAndRecords(t *testing.T) {
	for _, s := range []string{`9223372036854775807`, `-9223372036854775808`, `"long:134280801871504062"`, `1e20`, `-0.0`, `"float:nan"`, `"bytes:b64:/wA="`, `{"callback":null}`, `{"tuple":[true,false,null]}`, `{"int:7":"utf8:name","json:{\"tuple\":[1,2]}":3}`, `{"reduce":{"newobj":false,"callable":"global:Class","args":{"tuple":[]},"state":null,"list_items":[],"dict_items":[]}}`} {
		v, e := FromJSON([]byte(s))
		if e != nil {
			t.Fatalf("%s: %v", s, e)
		}
		b, e := Encode(v)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = Decode(b); e != nil {
			t.Fatal(e)
		}
	}
}
func TestTypedJSONRejectsMalformed(t *testing.T) {
	for _, s := range []string{`"plain"`, `{"ui":{}}`, `{"int:1":1,"int:1":2}`, `null null`, `"bytes:b64:!"`, `9223372036854775808`, `{"tuple":1}`, `{"instance":{}}`, `{"reduce":{}}`, `"long:bad"`, `{"bool:bad":1}`} {
		if _, e := FromJSON([]byte(s)); e == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}
