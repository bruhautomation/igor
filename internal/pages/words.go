package pages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A layout as data. It is nil, a bool, a float64, a string, a []any or a *dict, which keeps the order it
// was written in: a row of colors is shown in the order somebody gave them.

const (
	mostText  = 256 << 10
	mostDepth = 24
)

type dict struct {
	keys []string
	is   map[string]any
}

func newDict() *dict { return &dict{is: map[string]any{}} }

func (d *dict) put(k string, v any) {
	if _, there := d.is[k]; !there {
		d.keys = append(d.keys, k)
	}
	d.is[k] = v
}

// without is a copy that lacks some of it.
func (d *dict) without(names ...string) *dict {
	out := newDict()
	for _, k := range d.keys {
		if !slices.Contains(names, k) {
			out.put(k, d.is[k])
		}
	}
	return out
}

func text(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		return map[bool]string{true: "True", false: "False"}[v]
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func fromJSON(b []byte) (any, error) {
	if len(b) > mostText {
		return nil, fmt.Errorf("A layout can be %d KB at most.", mostText>>10)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	var value func(depth int) (any, error)
	value = func(depth int) (any, error) {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		if depth > mostDepth {
			return nil, errors.New("it is nested too deeply")
		}
		switch t {
		case json.Delim('['):
			out := []any{}
			for d.More() {
				v, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			_, err = d.Token()
			return out, err
		case json.Delim('{'):
			out := newDict()
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return nil, err
				}
				v, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				name, _ := k.(string)
				if _, twice := out.is[name]; twice {
					return nil, fmt.Errorf("%.40q is there twice in one place", name)
				}
				out.put(name, v)
			}
			_, err = d.Token()
			return out, err
		}
		return t, nil
	}
	v, err := value(0)
	if err == nil {
		if _, more := d.Token(); more != io.EOF {
			err = errors.New("there is something after its end")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("The layout cannot be read: %w.", err)
	}
	return v, nil
}

func fromYAML(b []byte) (any, error) {
	d := yaml.NewDecoder(bytes.NewReader(b))
	var root, more yaml.Node
	err := d.Decode(&root)
	if err == nil {
		if d.Decode(&more) != io.EOF {
			err = errors.New("there is more than one layout in it")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("The file is not YAML: %s.", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	var value func(n *yaml.Node, depth int) (any, error)
	value = func(n *yaml.Node, depth int) (any, error) {
		wrong := func(why string) error { return fmt.Errorf("The file cannot be used, line %d: %s.", n.Line, why) }
		switch {
		case depth > mostDepth:
			return nil, wrong("it is nested too deeply")
		case n.Kind == yaml.AliasNode || n.Anchor != "":
			return nil, wrong("a layout cannot use YAML's & and * (anchors); write it out, or make a control")
		}
		switch n.Kind {
		case yaml.DocumentNode:
			return value(n.Content[0], depth)
		case yaml.SequenceNode:
			out := []any{}
			for _, c := range n.Content {
				v, err := value(c, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			return out, nil
		case yaml.MappingNode:
			out := newDict()
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := n.Content[i]
				if k.Kind != yaml.ScalarNode || k.Anchor != "" {
					return nil, wrong("a name is one word or a few")
				}
				if _, twice := out.is[k.Value]; twice {
					return nil, fmt.Errorf("The file cannot be used, line %d: %.40q is there twice in one place.", k.Line, k.Value)
				}
				v, err := value(n.Content[i+1], depth+1)
				if err != nil {
					return nil, err
				}
				out.put(clean(k.Value), v)
			}
			return out, nil
		}
		switch n.ShortTag() {
		case "!!null":
			return nil, nil
		case "!!bool":
			var is bool
			if n.Decode(&is) == nil {
				return is, nil
			}
		case "!!int", "!!float":
			var is float64
			if n.Decode(&is) == nil {
				if math.IsNaN(is) || math.IsInf(is, 0) {
					return nil, wrong("that is not a number to work with")
				}
				return is, nil
			}
		}
		return clean(n.Value), nil
	}
	return value(&root, 0)
}

// clean has nothing in it that JSON would change.
func clean(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }

// asJSON writes a layout in the order it has.
func asJSON(v any) []byte {
	var out bytes.Buffer
	str := func(s string) {
		e := json.NewEncoder(&out)
		e.SetEscapeHTML(false)
		_ = e.Encode(s)
		out.Truncate(out.Len() - 1)
	}
	var put func(v any)
	put = func(v any) {
		switch v := v.(type) {
		case string:
			str(v)
		case *dict:
			out.WriteByte('{')
			for i, k := range v.keys {
				if i > 0 {
					out.WriteByte(',')
				}
				str(k)
				out.WriteByte(':')
				put(v.is[k])
			}
			out.WriteByte('}')
		case []any:
			out.WriteByte('[')
			for i, one := range v {
				if i > 0 {
					out.WriteByte(',')
				}
				put(one)
			}
			out.WriteByte(']')
		default:
			b, _ := json.Marshal(v)
			out.Write(b)
		}
	}
	put(v)
	return out.Bytes()
}

// Read makes a layout of what somebody wrote or pasted: YAML with its comments, or JSON. Whether it is a
// good one, Check says. A layout has no place for comments, so they end here.
func (b *Book) Read(text string) (json.RawMessage, error) {
	if len(text) > mostText {
		return nil, fmt.Errorf("A layout can be %d KB at most.", mostText>>10)
	}
	if t := strings.TrimSpace(text); strings.HasPrefix(t, "{") {
		if v, err := fromJSON([]byte(t)); err == nil {
			return asJSON(v), nil
		}
	}
	v, err := fromYAML([]byte(text))
	if err != nil {
		return nil, err
	}
	d, ok := v.(*dict)
	if !ok {
		return nil, errors.New("A layout starts with `pages:`.")
	}
	out := asJSON(d)
	if len(out) > mostText {
		return nil, fmt.Errorf("A layout can be %d KB at most.", mostText>>10)
	}
	return out, nil
}

// ------------------------------------------------------------ and back again

var (
	bare    = regexp.MustCompile(`^[A-Za-z_](?:[A-Za-z0-9_./() -]|:[A-Za-z0-9_])*$`)
	special = []string{"y", "n", "yes", "no", "on", "off", "true", "false", "null"}
)

func scalar(v any) string {
	s, ok := v.(string)
	if ok && bare.MatchString(s) && !strings.HasSuffix(s, " ") && !slices.Contains(special, strings.ToLower(s)) {
		return s
	}
	var out strings.Builder
	for _, r := range string(asJSON(v)) {
		if r >= 0x7f && r < 0xa0 || r == 0xfeff || r == 0xfffe || r == 0xffff { // YAML has these only by their number
			fmt.Fprintf(&out, "\\u%04x", r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// flow is a value on one line.
func flow(v any) string {
	var out []string
	switch v := v.(type) {
	case []any:
		for _, one := range v {
			out = append(out, flow(one))
		}
		return "[" + strings.Join(out, ", ") + "]"
	case *dict:
		for _, k := range v.keys {
			out = append(out, scalar(k)+": "+flow(v.is[k]))
		}
		return "{" + strings.Join(out, ", ") + "}"
	}
	return scalar(v)
}

// long says whether there is a list of parts, or of something like them, in a value: those get a line each.
func long(v any) bool {
	switch v := v.(type) {
	case []any:
		return slices.ContainsFunc(v, func(one any) bool { _, is := one.(*dict); return is })
	case *dict:
		return slices.ContainsFunc(v.keys, func(k string) bool { return long(v.is[k]) })
	}
	return false
}

func lines(out *strings.Builder, in string, v any) {
	field := func(lead, in, k string, v any) {
		out.WriteString(lead + scalar(k) + ":")
		if long(v) {
			out.WriteString("\n")
			lines(out, in+"  ", v)
		} else {
			out.WriteString(" " + flow(v) + "\n")
		}
	}
	switch v := v.(type) {
	case []any:
		for _, one := range v {
			d, ok := one.(*dict)
			if !ok || !long(d) {
				out.WriteString(in + "- " + flow(one) + "\n")
				continue
			}
			for i, k := range d.keys {
				field(in+map[bool]string{true: "- ", false: "  "}[i == 0], in+"  ", k, d.is[k])
			}
		}
	case *dict:
		for _, k := range v.keys {
			field(in, in, k, v.is[k])
		}
	}
}

// Text is a layout as a file somebody would write: a line for each part.
func (b *Book) Text(doc json.RawMessage) (string, error) {
	v, err := fromJSON(doc)
	if err != nil {
		return "", err
	}
	d, ok := v.(*dict)
	if !ok {
		return "", errors.New("A layout starts with `pages`.")
	}
	if len(d.keys) == 0 {
		return "{}\n", nil
	}
	var out strings.Builder
	lines(&out, "", d)
	return out.String(), nil
}
