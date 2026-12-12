package layout

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type node struct {
	text     string
	field    string
	optional []node
	isOpt    bool
}

var ErrSyntax = errors.New("template error")

func parse(s string) ([]node, error) {
	nodes, rest, err := parseUntil([]rune(s), false)
	if err != nil {
		return nil, err
	}
	if len(rest) > 0 {
		return nil, fmt.Errorf("%w: a ] has no matching [", ErrSyntax)
	}
	return nodes, nil
}

func parseUntil(r []rune, inOpt bool) ([]node, []rune, error) {
	var out []node
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			out = append(out, node{text: text.String()})
			text.Reset()
		}
	}
	for len(r) > 0 {
		c := r[0]
		switch c {
		case '\\':
			if len(r) > 1 {
				text.WriteRune(r[1])
				r = r[2:]
				continue
			}
			r = r[1:]
		case '{':
			end := slices.Index(r, '}')
			if end < 0 {
				return nil, nil, fmt.Errorf("%w: a { has no matching }", ErrSyntax)
			}
			name := strings.ToLower(strings.TrimSpace(string(r[1:end])))
			if !knownField(name) {
				return nil, nil, fmt.Errorf("%w: there is no field called {%s}", ErrSyntax, name)
			}
			flush()
			out = append(out, node{field: name})
			r = r[end+1:]
		case '}':
			return nil, nil, fmt.Errorf("%w: a } has no matching {", ErrSyntax)
		case '[':
			flush()
			inner, rest, err := parseUntil(r[1:], true)
			if err != nil {
				return nil, nil, err
			}
			if len(rest) == 0 || rest[0] != ']' {
				return nil, nil, fmt.Errorf("%w: a [ has no matching ]", ErrSyntax)
			}
			out = append(out, node{isOpt: true, optional: inner})
			r = rest[1:]
		case ']':
			if !inOpt {
				return nil, nil, fmt.Errorf("%w: a ] has no matching [", ErrSyntax)
			}
			flush()
			return out, r, nil
		default:
			text.WriteRune(c)
			r = r[1:]
		}
	}
	flush()
	return out, nil, nil
}

func render(nodes []node, values map[string]string) (string, bool) {
	var b strings.Builder
	complete := true
	for _, n := range nodes {
		switch {
		case n.isOpt:
			if s, ok := render(n.optional, values); ok {
				b.WriteString(s)
			}
		case n.field != "":
			v := values[n.field]
			if strings.TrimSpace(v) == "" {
				complete = false
			}
			b.WriteString(v)
		default:
			b.WriteString(n.text)
		}
	}
	return b.String(), complete
}

func uses(nodes []node, fields ...string) bool {
	for _, n := range nodes {
		if n.isOpt && uses(n.optional, fields...) {
			return true
		}
		if slices.Contains(fields, n.field) {
			return true
		}
	}
	return false
}

func hasText(nodes []node, chars string) bool {
	for _, n := range nodes {
		if n.isOpt && hasText(n.optional, chars) {
			return true
		}
		if strings.ContainsAny(n.text, chars) {
			return true
		}
	}
	return false
}
