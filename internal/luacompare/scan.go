package luacompare

import (
	"fmt"
	"regexp"
	"strings"
)

// Keep strings and balanced groups opaque when inspecting a call's arguments.
// This is a declaration scanner, not a Lua interpreter or a syntax validator.
type token struct {
	text             string
	line             int
	body             []token
	generatedRequire bool
}

// apply only rewrites the generator's exact require("./...") syntax.
var generatedPath = regexp.MustCompile(`^\("\./[^"]+"\)`)

var lexeme = regexp.MustCompile(`(?s)^(?:\s+|(?:--)?\[=*\[|--[^\r\n]*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\w+|\.\.|.)`)

func tokenize(source string) ([]token, error) {
	var tokens []token
	var stack [][]token
	line := 1
	for source != "" {
		word := lexeme.FindString(source)
		source = source[len(word):]
		start := line
		line += strings.Count(word, "\n")
		comment := strings.HasPrefix(word, "--")
		open := strings.TrimPrefix(word, "--")
		if len(open) >= 2 && open[0] == '[' && open[len(open)-1] == '[' && strings.Trim(open[1:len(open)-1], "=") == "" {
			close := "]" + open[1:len(open)-1] + "]"
			body, rest, ok := strings.Cut(source, close)
			if !ok {
				return nil, fmt.Errorf("unterminated long string or comment at line %d", start)
			}
			line += strings.Count(body, "\n")
			source = rest
			word = `"` + body + `"`
		}
		if comment || strings.TrimSpace(word) == "" {
			continue
		}
		switch word {
		case `"`, "'":
			return nil, fmt.Errorf("unterminated string at line %d", start)
		case "{", "(", "[":
			stack = append(stack, append(tokens, token{text: word, line: start}))
			tokens = nil
		case "}", ")", "]":
			if len(stack) == 0 {
				return nil, fmt.Errorf("unexpected %s at line %d", word, start)
			}
			parent := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			group := &parent[len(parent)-1]
			if !strings.Contains("{} () []", group.text+word) {
				return nil, fmt.Errorf("unmatched %s at line %d", word, start)
			}
			group.body = tokens
			tokens = parent
		default:
			if word[0] == '\'' {
				word = `"` + word[1:len(word)-1] + `"`
			}
			tokens = append(tokens, token{text: word, line: start, generatedRequire: word == "require" && generatedPath.MatchString(source)})
		}
	}
	if len(stack) != 0 {
		return nil, fmt.Errorf("unclosed group at end of file")
	}
	return tokens, nil
}

func (t token) literal() string {
	if strings.HasPrefix(t.text, `"`) {
		return t.text[1 : len(t.text)-1]
	}
	return ""
}

func literal(expr []token) string {
	if len(expr) == 1 {
		return expr[0].literal()
	}
	return ""
}

// Older generated files use this expression for paths relative to the caller.
var relativeDofilePrefix = func() string {
	ts, _ := tokenize(`(debug.getinfo(1, "S").source:match("^@(.*/)") or "")`)
	return signature(ts)
}()

// Only inspect fields at the current table level, never a nested match.name.
func fields(table token, visit func(string, []token)) {
	for rest := table.body; len(rest) > 0; {
		n := 0
		for n < len(rest) && rest[n].text != "," && rest[n].text != ";" {
			n++
		}
		if n >= 3 && rest[1].text == "=" {
			key := rest[0].text
			if key == "[" && len(rest[0].body) == 1 {
				key = rest[0].body[0].literal()
			}
			visit(key, rest[2:n])
		}
		if n == len(rest) {
			break
		}
		rest = rest[n+1:]
	}
}

// Compare declarations without relying on formatting, quote style or comments.
func signature(tokens []token) string {
	var out strings.Builder
	var write func([]token)
	write = func(ts []token) {
		for i, t := range ts {
			if i == len(ts)-1 && (t.text == "," || t.text == ";") {
				continue
			}
			out.WriteString(t.text)
			out.WriteByte(0)
			if t.body != nil {
				write(t.body)
				out.WriteByte(1)
			}
		}
	}
	write(tokens)
	return out.String()
}

// Normalize only known rule fields, leaving patterns such as class = "1"
// untouched. This affects the comparison, never the deployed Lua.
func normalizeRule(table token) {
	fields(table, func(key string, value []token) {
		if len(value) != 1 || value[0].text != "{" {
			return
		}
		switch key {
		case "match":
			fields(value[0], func(field string, v []token) {
				if len(v) != 1 {
					return
				}
				switch field {
				case "float", "modal", "xwayland", "pin", "fullscreen":
					switch v[0].text {
					case "false", "0", `"0"`:
						v[0].text = "false"
					case "true", "1", `"1"`:
						v[0].text = "true"
					}
				}
			})
		case "size", "min_size", "max_size":
			pair := value[0].body
			if len(pair) == 4 && pair[3].text == "," {
				pair = pair[:3]
			}
			if len(pair) == 3 && pair[1].text == "," && digits.MatchString(pair[0].text) && digits.MatchString(pair[2].text) {
				value[0] = token{text: `"` + pair[0].text + " " + pair[2].text + `"`}
			}
		}
	})
}

var digits = regexp.MustCompile(`^[0-9]+$`)
