package sexpr

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Values: the bundle's layers (styles, layout, data) are TOML tables,
// written as their values without a convention of their own:
//
//	(table :key value …)  a table, its keys sorted
//	(array value …)       an array
//	"text" 12 1.5 true    a string, an integer, a float, a boolean
//	(datetime "2024-05-01T10:00:00Z")  and datetime-local, date-local,
//	                      time-local for TOML's dates without a zone
//	nil                   nothing (YAML's null)

// TOML's zone-less dates are times in zones of its own; they are found
// once by reading them, so a value read back is the same value.
var localZones = func() map[string]*time.Location {
	var m map[string]any
	_, err := toml.Decode("a = 2000-01-02T03:04:05\nb = 2000-01-02\nc = 03:04:05\n", &m)
	out := map[string]*time.Location{}
	if err != nil {
		return out
	}
	for k, name := range map[string]string{"a": "datetime-local", "b": "date-local", "c": "time-local"} {
		if t, ok := m[k].(time.Time); ok {
			out[name] = t.Location()
		}
	}
	return out
}()

var localLayouts = map[string]string{
	"datetime-local": "2006-01-02T15:04:05.999999999",
	"date-local":     "2006-01-02",
	"time-local":     "15:04:05.999999999",
}

// Value writes a value (what TOML or YAML decodes to).
func Value(v any) Node {
	if v == nil {
		return Sym("nil")
	}
	if t, ok := v.(time.Time); ok {
		for name, loc := range localZones {
			if t.Location() == loc {
				return L(Sym(name), Str(t.Format(localLayouts[name])))
			}
		}
		return L(Sym("datetime"), Str(t.Format(time.RFC3339Nano)))
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		return Bool(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return IntNode(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Node{Kind: Int, Text: strconv.FormatUint(rv.Uint(), 10)}
	case reflect.Float32, reflect.Float64:
		return FloatNode(rv.Float())
	case reflect.String:
		return Str(rv.String())
	case reflect.Slice, reflect.Array:
		n := L(Sym("array"))
		for i := 0; i < rv.Len(); i++ {
			n.Items = append(n.Items, Value(rv.Index(i).Interface()))
		}
		return n
	case reflect.Map:
		n := L(Sym("table"))
		keys := make([]string, 0, rv.Len())
		byKey := map[string]reflect.Value{}
		for _, k := range rv.MapKeys() {
			s := fmt.Sprint(k.Interface())
			keys = append(keys, s)
			byKey[s] = rv.MapIndex(k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			n.Items = append(n.Items, Kw(k), Value(byKey[k].Interface()))
		}
		return n
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return Sym("nil")
		}
		return Value(rv.Elem().Interface())
	}
	return Str(fmt.Sprint(v))
}

// FloatNode is a float, written so it reads back as one.
func FloatNode(f float64) Node {
	switch {
	case math.IsNaN(f):
		return Sym("nan")
	case math.IsInf(f, 1):
		return Sym("+inf")
	case math.IsInf(f, -1):
		return Sym("-inf")
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return Node{Kind: Float, Text: s}
}

// ReadValue reads a value: tables as map[string]any, arrays as []any,
// integers as int64, floats as float64.
func ReadValue(n Node) (any, error) {
	switch n.Kind {
	case String:
		return n.Text, nil
	case Int:
		return strconv.ParseInt(n.Text, 10, 64)
	case Float:
		return strconv.ParseFloat(n.Text, 64)
	case Symbol:
		switch n.Text {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "nil":
			return nil, nil
		case "nan":
			return math.NaN(), nil
		case "+inf":
			return math.Inf(1), nil
		case "-inf":
			return math.Inf(-1), nil
		}
		return nil, errAt(n, "%s is not a value", n.Text)
	case Keyword:
		return nil, errAt(n, ":%s without a table", n.Text)
	}
	switch h := n.Head(); h {
	case "table":
		return ReadTable(n)
	case "array":
		out := []any{}
		for _, it := range n.Items[1:] {
			v, err := ReadValue(it)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case "datetime", "datetime-local", "date-local", "time-local":
		if len(n.Items) != 2 || n.Items[1].Kind != String {
			return nil, errAt(n, "(%s \"…\")", h)
		}
		if h == "datetime" {
			return time.Parse(time.RFC3339Nano, n.Items[1].Text)
		}
		loc := localZones[h]
		if loc == nil {
			loc = time.UTC
		}
		return time.ParseInLocation(localLayouts[h], n.Items[1].Text, loc)
	}
	return nil, errAt(n, "%s is not a value", short(Flat(n)))
}

// Table writes a table's keys and values as :key value pairs after a head.
func Table(head string, m map[string]any) Node {
	t := Value(m)
	t.Items[0] = Sym(head)
	return t
}

// ReadTable reads (head :key value …) as a table, whatever its head.
func ReadTable(n Node) (map[string]any, error) {
	out := map[string]any{}
	for i := 1; i < len(n.Items); i += 2 {
		k := n.Items[i]
		if k.Kind != Keyword || i+1 >= len(n.Items) {
			return nil, errAt(k, "a table holds :key value pairs, not %s", short(Flat(k)))
		}
		v, err := ReadValue(n.Items[i+1])
		if err != nil {
			return nil, err
		}
		out[k.Text] = v
	}
	return out, nil
}
