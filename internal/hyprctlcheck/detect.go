package hyprctlcheck

import (
	"path"
	"regexp"
	"strings"
)

// Finding is a legacy hyprctl call at a one-based source line.
type Finding struct {
	Path        string
	Line        int
	Suggestion  string
	Usage       Usage
	UsageReason string
	replacement string
}

const executable = "(?:(?:/[A-Za-z0-9_.-]+)*/)?hyprctl"

var (
	commandPattern = regexp.MustCompile("(^|[ \t\"'\x60=,(;&|])" +
		"(" + executable + ")[\"']?[ \t]+" +
		"(?:-i[ \t]+[A-Za-z0-9_-]+[ \t]+|--instance[ \t]+[A-Za-z0-9_-]+[ \t]+|--instance=[A-Za-z0-9_-]+[ \t]+|-[jq][ \t]+)*" +
		"(dispatch|keyword|--batch)(?:[ \t]+|$)")
	argvPattern = regexp.MustCompile("(^|[\\[(,])[ \t]*[\"']" + executable +
		"[\"'][ \t]*,[ \t]*[\"'](dispatch|keyword|--batch)[\"'](?:[ \t]*,[ \t]*(.*))?")
	dpmsPattern = regexp.MustCompile("^([ \t]*(?:on-timeout|on-resume|(?:before|after)_sleep_cmd|on_(?:un)?lock_cmd|(?:un)?lock_cmd|exec(?:-once|-shutdown)?)[ \t]*=[ \t]*)(" +
		executable + ")[ \t]+dispatch[ \t]+dpms[ \t]+(off|on)([ \t]*(?:[ \t]+#.*)?)$")
	workspaceSelector = regexp.MustCompile("^[+-]?[0-9]+$")
	windowAddress     = regexp.MustCompile("^address:(0x[0-9a-fA-F]+|\\{address\\})$")
)

func detect(filePath string, content []byte) []Finding {
	lines := strings.Split(string(content), "\n")
	var findings []Finding
	var blockEnd string
	for i := 0; i < len(lines); i++ {
		original := strings.TrimSuffix(lines[i], "\r")
		line := withoutComments(original, path.Ext(filePath), &blockEnd)
		if !strings.Contains(line, "hyprctl") {
			continue
		}
		start := i
		for i+1 < len(lines) && continued(line) {
			line = strings.TrimSuffix(strings.TrimRight(line, " \t"), "\\") + " " +
				strings.TrimLeft(withoutComments(strings.TrimSuffix(lines[i+1], "\r"), path.Ext(filePath), &blockEnd), " \t")
			i++
		}

		suggestions := commandSuggestions(line)
		if len(suggestions) == 0 {
			continue
		}
		finding := Finding{Path: filePath, Line: start + 1, Suggestion: strings.Join(suggestions, " Also: ")}
		if start == i && (start == 0 || !continued(strings.TrimSuffix(lines[start-1], "\r"))) && len(suggestions) == 1 {
			finding.replacement = dpmsReplacement(filePath, original)
		}
		findings = append(findings, finding)
	}
	return findings
}

func continued(line string) bool {
	line = strings.TrimRight(line, " \t")
	return (len(line)-len(strings.TrimRight(line, "\\")))%2 != 0
}

// withoutComments keeps command strings but removes line and common block
// comments so examples in disabled config do not show up as active calls.
func withoutComments(line, extension string, blockEnd *string) string {
	var slashComments bool
	switch extension {
	case "", ".json", ".jsonc", ".json5", ".js", ".ts", ".qml", ".kdl":
		slashComments = true
	}
	var clean strings.Builder
	var quote byte
	for i := 0; i < len(line); {
		if *blockEnd != "" {
			end := strings.Index(line[i:], *blockEnd)
			if end == -1 {
				break
			}
			i += end + len(*blockEnd)
			*blockEnd = ""
			clean.WriteByte(' ')
			continue
		}
		c := line[i]
		rest := line[i:]
		if quote == 0 {
			switch {
			case extension == ".lua" && strings.HasPrefix(rest, "--[["):
				*blockEnd = "]]"
				i += len("--[[")
				continue
			case slashComments && strings.HasPrefix(rest, "/*"):
				*blockEnd = "*/"
				i += len("/*")
				continue
			case extension == ".lua" && strings.HasPrefix(rest, "--"):
				return clean.String()
			case slashComments && strings.HasPrefix(rest, "//"):
				return clean.String()
			case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
				return clean.String()
			}
		}
		clean.WriteByte(c)
		switch {
		case c == '\\' && i+1 < len(line) && quote != '\'':
			i++
			clean.WriteByte(line[i])
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"' || c == '\x60'):
			quote = c
		}
		i++
	}
	return clean.String()
}

func commandSuggestions(line string) []string {
	var suggestions []string
	matches := commandPattern.FindAllStringSubmatchIndex(line, -1)
	for i, match := range matches {
		end := len(line)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		op := line[match[6]:match[7]]
		args := trimCommandArgs(line[match[1]:end])
		if suggestion := suggest(op, args); suggestion != "" {
			suggestions = append(suggestions, suggestion)
		}
	}
	for _, match := range argvPattern.FindAllStringSubmatch(line, -1) {
		args := trimCommandArgs(strings.ReplaceAll(match[3], ",", " "))
		if suggestion := suggest(match[2], args); suggestion != "" {
			suggestions = append(suggestions, suggestion)
		}
	}
	return suggestions
}

func trimCommandArgs(args string) string {
	return strings.TrimLeft(strings.TrimSpace(strings.ReplaceAll(args, "\\\"", "\"")), "'\"")
}

func suggest(op, args string) string {
	fields := strings.Fields(args)
	switch op {
	case "keyword":
		if len(fields) > 0 && strings.Trim(fields[0], "'\"") == "cursor:zoom_factor" {
			return "Use hyprctl eval with hl.config({ [\"cursor.zoom_factor\"] = value }); preserve and validate the original numeric value."
		}
		return "Use hyprctl eval with hl.config(...) for options, or the corresponding Lua API for directives; verify the arguments."
	case "--batch":
		if strings.ContainsAny(args, "$\x60") {
			return "Review the generated batch for legacy subcommands; replace legacy dispatches with Lua dispatch expressions."
		}
		for _, subcommand := range strings.Split(args, ";") {
			if sub := strings.Fields(subcommand); len(sub) > 0 && (sub[0] == "keyword" || sub[0] == "dispatch" && (len(sub) == 1 || !strings.HasPrefix(strings.TrimLeft(sub[1], "'\""), "hl."))) {
				return "Review the batch and migrate its legacy subcommands individually; preserve shell quoting and order."
			}
		}
		return ""
	}

	if strings.HasPrefix(args, "hl.") {
		return ""
	}
	if len(fields) == 0 {
		return "Review this multiline or incomplete dispatch and use a Lua hl.dsp.* expression."
	}
	for i, field := range fields {
		fields[i] = strings.Trim(field, "'\",)]")
	}
	switch fields[0] {
	case "dpms":
		if len(fields) > 1 && (fields[1] == "off" || fields[1] == "on") {
			command := dpmsCommand("hyprctl", fields[1])
			if len(fields) > 2 {
				return "Use " + command + " for the DPMS action; preserve any monitor selector and surrounding command logic."
			}
			return "Use " + command + "."
		}
		return "Use hl.dsp.dpms({ action = \"enable\" | \"disable\" | \"toggle\" }) with the original action and optional monitor."
	case "focuswindow":
		if len(fields) > 1 && windowAddress.MatchString(fields[1]) {
			return "Use hyprctl dispatch 'hl.dsp.focus({ window = \"" + fields[1] + "\" })'; preserve the surrounding quoting."
		}
		return "Use hl.dsp.focus({ window = ... }) and preserve the original window selector."
	case "setprop":
		return "Use hl.dsp.window.set_prop({ window = ..., prop = ..., value = ... }); pass the property and value as strings."
	case "workspace", "movetoworkspace", "movetoworkspacesilent":
		if len(fields) > 1 && workspaceSelector.MatchString(fields[1]) {
			arg := "workspace = \"" + fields[1] + "\""
			if fields[0] == "workspace" {
				return "Use hyprctl dispatch 'hl.dsp.focus({ " + arg + " })'; preserve any surrounding command logic."
			}
			if fields[0] == "movetoworkspacesilent" {
				arg += ", follow = false"
			}
			return "Use hyprctl dispatch 'hl.dsp.window.move({ " + arg + " })'; preserve any surrounding command logic."
		}
		return "Use hl.dsp.focus({ workspace = ... }) to switch workspaces or hl.dsp.window.move({ workspace = ..., follow = false }) for a silent move."
	case "killactive":
		return "Use hyprctl dispatch 'hl.dsp.window.close()'."
	case "fullscreen":
		return "Use hl.dsp.window.fullscreen({ mode = \"fullscreen\" }) for mode 0 or mode = \"maximized\" for mode 1; preserve any action."
	}
	return "Map the legacy dispatcher to its Lua hl.dsp.* equivalent and review any variables, arguments, or shell logic."
}

func dpmsCommand(exe, legacyAction string) string {
	action := "enable"
	if legacyAction == "off" {
		action = "disable"
	}
	return exe + " dispatch 'hl.dsp.dpms({ action = \"" + action + "\" })'"
}

func dpmsReplacement(filePath, line string) string {
	if !strings.HasPrefix(filePath, "hypr/") || path.Ext(filePath) != ".conf" || strings.Contains(filePath, "/scripts/") {
		return ""
	}
	matches := dpmsPattern.FindStringSubmatch(line)
	if len(matches) == 0 {
		return ""
	}
	key := strings.TrimSpace(strings.SplitN(matches[1], "=", 2)[0])
	if (path.Base(filePath) == "hypridle.conf") == strings.HasPrefix(key, "exec") {
		return ""
	}
	return matches[1] + dpmsCommand(matches[2], matches[3]) + matches[4]
}
