package bluemarshal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// FromJSON imports the typed JSON produced by ToJSON, preserving numeric types.
// Plain JSON is not supported. Shared reference identity and dictionary ordering
// are not represented by this JSON format. No object callbacks are executed.
func FromJSON(data []byte) (*Value, error) {
	if len(data) > 256<<20 {
		return nil, fmt.Errorf("JSON size limit exceeded")
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("invalid UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	p := jsonImporter{}
	x, err := p.read(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing JSON data")
	}
	return p.value(x, 0)
}

type jsonImporter struct{ nodes int }

func (p *jsonImporter) read(d *json.Decoder, depth int) (any, error) {
	p.nodes++
	if depth > 256 || p.nodes > maxNodes {
		return nil, fmt.Errorf("JSON nesting or object limit exceeded")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return nil, e
			}
			s, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("invalid JSON key")
			}
			if _, ok = m[s]; ok {
				return nil, fmt.Errorf("duplicate JSON key %q", s)
			}
			v, e := p.read(d, depth+1)
			if e != nil {
				return nil, e
			}
			m[s] = v
		}
		_, err = d.Token()
		return m, err
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, e := p.read(d, depth+1)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		_, err = d.Token()
		return a, err
	}
	return t, nil
}
func (p *jsonImporter) items(x any, depth int) ([]*Value, error) {
	a, ok := x.([]any)
	if !ok {
		return nil, fmt.Errorf("expected JSON array")
	}
	out := make([]*Value, 0, len(a))
	for _, x := range a {
		v, e := p.value(x, depth+1)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (p *jsonImporter) value(x any, depth int) (*Value, error) {
	if depth > 256 {
		return nil, fmt.Errorf("JSON nesting limit exceeded")
	}
	v := &Value{}
	switch x := x.(type) {
	case nil:
		v.Kind = TY_NONE
	case bool:
		v.Kind = TY_FALSE
		if x {
			v.Kind = TY_TRUE
		}
	case json.Number:
		if strings.ContainsAny(string(x), ".eE") {
			n, e := x.Float64()
			if e != nil {
				return nil, e
			}
			v.Kind = TY_FLOAT
			v.Float = n
		} else {
			n, e := x.Int64()
			if e != nil {
				return nil, fmt.Errorf("integer out of range; use long: prefix: %w", e)
			}
			v.Kind = TY_INT64
			v.Int = n
		}
	case string:
		prefix, s, ok := strings.Cut(x, ":")
		if !ok {
			return nil, fmt.Errorf("expected typed string, got %q", x)
		}
		switch prefix {
		case "bytes":
			v.Kind = TY_BUFFER
			if strings.HasPrefix(s, "b64:") {
				b, e := base64.StdEncoding.DecodeString(s[4:])
				if e != nil {
					return nil, e
				}
				s = string(b)
			}
			v.Text = s
		case "utf8":
			v.Kind = TY_UTF8
			v.Text = s
		case "global":
			v.Kind = TY_GLOBAL
			v.Text = s
		case "long":
			n, ok := new(big.Int).SetString(s, 10)
			if !ok {
				return nil, fmt.Errorf("invalid long integer")
			}
			v.Kind = TY_LONG
			v.Text = n.String()
		case "float":
			n, e := strconv.ParseFloat(s, 64)
			if e != nil {
				return nil, e
			}
			v.Kind = TY_FLOAT
			v.Float = n
		default:
			return nil, fmt.Errorf("unknown typed string prefix %q", prefix)
		}
	case []any:
		v.Kind = TY_LIST
		items, e := p.items(x, depth)
		if e != nil {
			return nil, e
		}
		v.Items = items
	case map[string]any:
		if a, ok := x["tuple"]; ok && len(x) == 1 {
			v.Kind = TY_TUPLE
			items, e := p.items(a, depth)
			if e != nil {
				return nil, e
			}
			v.Items = items
			return v, nil
		}
		if a, ok := x["callback"]; ok && len(x) == 1 {
			v.Kind = TY_CALLBACK
			item, e := p.value(a, depth+1)
			if e != nil {
				return nil, e
			}
			v.Items = []*Value{item}
			return v, nil
		}
		if a, ok := x["instance"]; ok && len(x) == 1 {
			m, ok := a.(map[string]any)
			if !ok || len(m) != 2 {
				return nil, fmt.Errorf("invalid instance")
			}
			class, ok := m["class"].(string)
			if !ok {
				return nil, fmt.Errorf("invalid instance class")
			}
			state, ok := m["state"]
			if !ok {
				return nil, fmt.Errorf("missing instance state")
			}
			s, e := p.value(state, depth+1)
			if e != nil {
				return nil, e
			}
			v.Kind = TY_INSTANCE
			v.Items = []*Value{{Kind: TY_BUFFER, Text: class}, s}
			return v, nil
		}
		if a, ok := x["reduce"]; ok && len(x) == 1 {
			return p.reduce(a, depth+1)
		}
		v.Kind = TY_DICT
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			key, e := p.key(k, depth+1)
			if e != nil {
				return nil, e
			}
			item, e := p.value(x[k], depth+1)
			if e != nil {
				return nil, e
			}
			v.Pairs = append(v.Pairs, Pair{key, item})
		}
	default:
		return nil, fmt.Errorf("invalid typed JSON value")
	}
	return v, nil
}
func (p *jsonImporter) key(s string, depth int) (*Value, error) {
	if s == "none" {
		return &Value{Kind: TY_NONE}, nil
	}
	if strings.HasPrefix(s, "bool:") {
		if s == "bool:true" {
			return &Value{Kind: TY_TRUE}, nil
		}
		if s == "bool:false" {
			return &Value{Kind: TY_FALSE}, nil
		}
		return nil, fmt.Errorf("invalid boolean key")
	}
	if strings.HasPrefix(s, "int:") {
		n, e := strconv.ParseInt(s[4:], 10, 64)
		return &Value{Kind: TY_INT64, Int: n}, e
	}
	if strings.HasPrefix(s, "json:") {
		d := json.NewDecoder(strings.NewReader(s[5:]))
		d.UseNumber()
		x, e := p.read(d, depth)
		if e != nil {
			return nil, e
		}
		if _, e = d.Token(); e != io.EOF {
			return nil, fmt.Errorf("trailing JSON key data")
		}
		return p.value(x, depth)
	}
	return p.value(s, depth)
}
func (p *jsonImporter) reduce(x any, depth int) (*Value, error) {
	m, ok := x.(map[string]any)
	if !ok || len(m) != 6 {
		return nil, fmt.Errorf("invalid reduce record")
	}
	for _, k := range []string{"newobj", "callable", "args", "state", "list_items", "dict_items"} {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("missing reduce field %s", k)
		}
	}
	newobj, ok := m["newobj"].(bool)
	if !ok {
		return nil, fmt.Errorf("invalid newobj flag")
	}
	v := &Value{Kind: TY_REDUCE}
	payload := &Value{Kind: TY_TUPLE}
	if newobj {
		v.Kind = TY_NEWOBJ
		if m["callable"] != nil {
			return nil, fmt.Errorf("newobj callable must be null")
		}
	} else {
		c, e := p.value(m["callable"], depth+1)
		if e != nil {
			return nil, e
		}
		payload.Items = append(payload.Items, c)
	}
	args, e := p.value(m["args"], depth+1)
	if e != nil {
		return nil, e
	}
	payload.Items = append(payload.Items, args)
	if m["state"] != nil {
		s, e := p.value(m["state"], depth+1)
		if e != nil {
			return nil, e
		}
		payload.Items = append(payload.Items, s)
	}
	items, e := p.items(m["list_items"], depth)
	if e != nil {
		return nil, e
	}
	v.Items = append([]*Value{payload}, items...)
	pairs, ok := m["dict_items"].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid reduce dictionary")
	}
	for _, x := range pairs {
		a, ok := x.([]any)
		if !ok || len(a) != 2 {
			return nil, fmt.Errorf("invalid reduce pair")
		}
		k, e := p.value(a[0], depth+1)
		if e != nil {
			return nil, e
		}
		s, e := p.value(a[1], depth+1)
		if e != nil {
			return nil, e
		}
		v.Pairs = append(v.Pairs, Pair{k, s})
	}
	return v, nil
}
