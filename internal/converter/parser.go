package converter

import (
	"bufio"
	"fmt"
	"strings"
)

func parse(file, source string) ([]Node, error) {
	scanner := bufio.NewScanner(strings.NewReader(source))
	var (
		root  []Node
		stack []Section
	)

	appendNode := func(node Node) {
		if len(stack) == 0 {
			root = append(root, node)
			return
		}
		current := stack[len(stack)-1]
		current.Body = append(current.Body, node)
		stack[len(stack)-1] = current
	}

	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		switch {
		case trimmed == "":
			appendNode(Blank{baseNode: baseNode{pos: Position{File: file, Line: lineNumber}, raw: line}})
		case strings.HasPrefix(trimmed, "#"):
			appendNode(Comment{baseNode: baseNode{pos: Position{File: file, Line: lineNumber}, raw: line}, Text: trimmed})
		case isSectionEnd(trimmed):
			if len(stack) == 0 {
				return nil, fmt.Errorf("%s:%d: unexpected closing brace", file, lineNumber)
			}
			closed := stack[len(stack)-1]
			closed.End = line
			stack = stack[:len(stack)-1]
			appendNode(closed)
		case isSectionStart(trimmed):
			name := sectionStartName(trimmed)
			stack = append(stack, Section{baseNode: baseNode{pos: Position{File: file, Line: lineNumber}, raw: line}, Name: name})
		case strings.Contains(trimmed, "="):
			parts := strings.SplitN(trimmed, "=", 2)
			name := strings.TrimSpace(parts[0])
			value := stripInlineComment(strings.TrimSpace(parts[1]))
			nodePos := baseNode{pos: Position{File: file, Line: lineNumber}, raw: line}
			var section string
			if len(stack) > 0 {
				section = stack[len(stack)-1].Name
			}
			if strings.HasPrefix(name, "$ ") {
				appendNode(Directive{baseNode: nodePos, Name: name, Value: value})
			} else if strings.HasPrefix(name, "$") {
				appendNode(Variable{baseNode: nodePos, Name: strings.TrimPrefix(name, "$"), Value: value})
			} else if isDirective(name, section) {
				appendNode(Directive{baseNode: nodePos, Name: name, Value: value})
			} else {
				appendNode(KeyValue{baseNode: nodePos, Key: name, Value: value})
			}
		default:
			appendNode(Directive{baseNode: baseNode{pos: Position{File: file, Line: lineNumber}, raw: line}, Name: trimmed})
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: scan input: %w", file, err)
	}
	if len(stack) > 0 {
		open := stack[len(stack)-1]
		return nil, fmt.Errorf("%s:%d: unclosed section %q", file, open.Position().Line, open.Name)
	}

	return root, nil
}

func isSectionStart(line string) bool {
	beforeComment := stripInlineComment(line)
	return strings.HasSuffix(strings.TrimSpace(beforeComment), "{")
}

func sectionStartName(line string) string {
	beforeComment := stripInlineComment(line)
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(beforeComment), "{"))
}

func isSectionEnd(line string) bool {
	return stripInlineComment(line) == "}"
}

func stripInlineComment(value string) string {
	var quote rune
	for index, char := range value {
		switch char {
		case '\'', '"':
			if quote == 0 {
				quote = char
			} else if quote == char && (index == 0 || value[index-1] != '\\') {
				quote = 0
			}
		case '#':
			if quote == 0 && (index == 0 || value[index-1] == ' ' || value[index-1] == '\t') {
				return strings.TrimSpace(value[:index])
			}
		}
	}
	return value
}

func isDirective(name, section string) bool {
	if strings.HasPrefix(name, "bind") {
		return true
	}
	switch name {
	case "animation":
		switch section {
		case "windowrule", "windowrulev2", "layerrule", "workspace":
			return false
		default:
			return true
		}
	case "workspace":
		return section != "windowrule" && section != "windowrulev2"
	case "source", "monitor", "env", "envd", "exec", "exec-once", "execr-once", "exec-shutdown", "windowrule", "windowrulev2", "layerrule", "bezier", "gesture", "permission", "submap":
		return true
	default:
		return false
	}
}
