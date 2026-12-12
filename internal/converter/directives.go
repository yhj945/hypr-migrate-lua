package converter

import (
	"path/filepath"
	"strconv"
	"strings"
)

func emitDirective(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext) {
	switch directive.Name {
	case "source":
		emitSource(builder, directive, indent, report, ctx)
	case "env", "envd":
		emitEnv(builder, directive, indent, report)
	case "exec":
		emitExec(builder, directive, indent, report, ctx)
	case "exec-once":
		emitExecOnce(builder, directive, indent, report, ctx)
	case "exec-shutdown":
		emitExecOnEvent(builder, directive, indent, report, ctx, "hyprland.shutdown")
	case "monitor":
		emitMonitor(builder, directive, indent, report)
	case "submap":
		emitSubmap(builder, directive, indent, report, ctx)
	case "workspace":
		emitWorkspaceRule(builder, directive, indent, report)
	case "layerrule":
		emitLayerRule(builder, directive, indent, report)
	case "windowrule", "windowrulev2":
		emitWindowRule(builder, directive, indent, report)
	case "gesture":
		emitGesture(builder, directive, indent, report)
	case "permission":
		emitPermission(builder, directive, indent, report)
	case "bezier":
		emitBezier(builder, directive, indent, report)
	case "animation":
		emitAnimation(builder, directive, indent, report)
	default:
		if strings.HasPrefix(directive.Name, "bind") {
			emitBind(builder, directive, indent, report, ctx)
			return
		}
		emitUnsupportedDirective(builder, directive, indent, report)
	}
}

func emitVariable(builder *strings.Builder, variable Variable, report *Report, ctx *generateContext) {
	name, ok := luaVariableName(variable.Name)
	if !ok {
		emitManualReview(builder, 0, "unsupported variable name", originalLine(variable))
		report.AddFlag(variable.Position().File, variable.Position().Line, "unsupported variable name")
		return
	}
	ctx.variables[variable.Name] = name
	ctx.variableValues[variable.Name] = strings.TrimSpace(variable.Value)
	builder.WriteString(name)
	builder.WriteString(" = ")
	builder.WriteString(formatValue(variable.Value))
	builder.WriteByte('\n')
	report.AddTranslated(1)
}

func emitSource(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext) {
	if IsNonHyprlandToolConfig(directive.Value) {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	path := luaRequirePathForSource(directive.Value, directive.Position().File, ctx.configRoot)
	if path == "" {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("require(")
	builder.WriteString(luaQuote(path))
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func IsNonHyprlandToolConfig(path string) bool {
	switch filepath.Base(strings.TrimSpace(path)) {
	case "hyprlock.conf", "hyprpaper.conf", "hypridle.conf":
		return true
	default:
		return false
	}
}

func emitEnv(builder *strings.Builder, directive Directive, indent int, report *Report) {
	key, value, ok := splitCommaPair(directive.Value)
	if !ok {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.env(")
	builder.WriteString(luaQuote(key))
	builder.WriteString(", ")
	builder.WriteString(luaQuote(value))
	builder.WriteString(")\n")
	report.AddTranslated(1)
	if directive.Name == "envd" {
		report.AddFlag(directive.Position().File, directive.Position().Line, "envd systemd/dbus propagation requires manual review")
	}
}

func emitExec(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext) {
	command, rules, ok := execCommandExpression(directive.Value, ctx)
	if !ok {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	emitExecCall(builder, command, rules)
	builder.WriteByte('\n')
	report.AddTranslated(1)
}

func emitExecOnce(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext) {
	emitExecOnEvent(builder, directive, indent, report, ctx, "hyprland.start")
}

func emitExecOnEvent(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext, event string) {
	command, rules, ok := execCommandExpression(directive.Value, ctx)
	if !ok {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.on(")
	builder.WriteString(luaQuote(event))
	builder.WriteString(", function()\n")
	writeIndent(builder, indent+4)
	emitExecCall(builder, command, rules)
	builder.WriteByte('\n')
	writeIndent(builder, indent)
	builder.WriteString("end)\n")
	report.AddTranslated(1)
}

func emitExecCall(builder *strings.Builder, command string, rules []string) {
	builder.WriteString("hl.exec_cmd(")
	builder.WriteString(command)
	for _, rule := range rules {
		builder.WriteString(", ")
		builder.WriteString(rule)
	}
	builder.WriteByte(')')
}

func execCommandExpression(value string, ctx *generateContext) (string, []string, bool) {
	command := strings.TrimSpace(value)
	if command == "" {
		return "", nil, false
	}
	var rules []string
	if strings.HasPrefix(command, "[") {
		end := strings.Index(command, "]")
		if end <= 0 {
			return "", nil, false
		}
		rawRules := strings.Split(command[1:end], ";")
		ruleEntries := make([]tableEntry, 0, len(rawRules))
		for _, rule := range rawRules {
			rule = strings.TrimSpace(rule)
			if rule != "" {
				ruleEntries = append(ruleEntries, tableEntry{value: luaQuote(rule)})
			}
		}
		if len(ruleEntries) == 0 {
			return "", nil, false
		}
		var rulesBuilder strings.Builder
		writeArrayTable(&rulesBuilder, ruleEntries)
		rules = append(rules, rulesBuilder.String())
		command = strings.TrimSpace(command[end+1:])
		if command == "" {
			return "", nil, false
		}
	}
	commandExpression, ok := interpolatedStringExpression(command, ctx)
	if !ok {
		return "", nil, false
	}
	return commandExpression, rules, true
}

func emitMonitor(builder *strings.Builder, directive Directive, indent int, report *Report) {
	fields := splitCommaFields(directive.Value, -1)
	if len(fields) < 2 {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	if len(fields) == 2 && fields[1] == "disable" {
		writeIndent(builder, indent)
		builder.WriteString("hl.monitor({ output = ")
		builder.WriteString(luaQuote(fields[0]))
		builder.WriteString(", disabled = true })\n")
		report.AddTranslated(1)
		return
	}
	if len(fields) < 4 || (len(fields)-4)%2 != 0 {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	entries := []tableEntry{
		{key: "output", value: luaQuote(fields[0])},
		{key: "mode", value: formatValue(fields[1])},
		{key: "position", value: formatValue(fields[2])},
		{key: "scale", value: formatValue(fields[3])},
	}
	for i := 4; i+1 < len(fields); i += 2 {
		key := normalizeRuleKey(fields[i])
		if key == "" {
			emitUnsupportedDirective(builder, directive, indent, report)
			return
		}
		entries = append(entries, tableEntry{key: key, value: formatValue(fields[i+1])})
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.monitor(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitBind(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext) {
	minFields := 3
	splitCount := 4
	flags := strings.TrimPrefix(directive.Name, "bind")
	if !supportedBindFlags(flags) {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	hasDescription := strings.Contains(flags, "d")
	if hasDescription {
		minFields = 4
		splitCount = 5
	}
	fields := splitCommaFields(directive.Value, splitCount)
	if len(fields) < minFields {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	mods := fields[0]
	key := fields[1]
	description := ""
	dispatcherIndex := 2
	if hasDescription {
		description = fields[2]
		dispatcherIndex = 3
	}
	dispatcher := fields[dispatcherIndex]
	argument := ""
	if dispatcherIndex+1 < len(fields) {
		argument = fields[dispatcherIndex+1]
	}
	dispatcherExpr, ok := bindDispatcherExpression(dispatcher, argument, strings.Contains(flags, "m"), ctx)
	if !ok {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	options := bindOptions(directive.Name, description)
	keyExpression := bindKeyExpression(mods, key, ctx)
	if keyExpression == "" {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.bind(")
	builder.WriteString(keyExpression)
	builder.WriteString(", ")
	builder.WriteString(dispatcherExpr)
	if len(options) > 0 {
		builder.WriteString(", ")
		writeInlineTable(builder, options)
	}
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitSubmap(builder *strings.Builder, directive Directive, indent int, report *Report, ctx *generateContext) {
	name := strings.TrimSpace(directive.Value)
	if name == "" {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	if name == "reset" {
		if ctx.activeSubmap != "" {
			closeActiveSubmap(builder, ctx)
		}
		report.AddTranslated(1)
		return
	}
	if ctx.activeSubmap != "" {
		closeActiveSubmap(builder, ctx)
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.define_submap(")
	builder.WriteString(luaQuote(name))
	builder.WriteString(", function()\n")
	ctx.activeSubmap = name
	ctx.activeSubmapPad = indent
	report.AddTranslated(1)
}

func closeActiveSubmap(builder *strings.Builder, ctx *generateContext) {
	writeIndent(builder, ctx.activeSubmapPad)
	builder.WriteString("end)\n")
	ctx.activeSubmap = ""
	ctx.activeSubmapPad = 0
}

func emitWorkspaceRule(builder *strings.Builder, directive Directive, indent int, report *Report) {
	fields := splitCommaFields(directive.Value, -1)
	if len(fields) == 0 || fields[0] == "" {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	entries := []tableEntry{{key: "workspace", value: luaQuote(fields[0])}}
	for _, field := range fields[1:] {
		key, value, ok := strings.Cut(field, ":")
		if !ok || strings.TrimSpace(key) == "" {
			continue
		}
		entries = append(entries, tableEntry{key: normalizeWorkspaceRuleKey(key), value: formatValue(value)})
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.workspace_rule(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitLayerRule(builder *strings.Builder, directive Directive, indent int, report *Report) {
	entries, ok := ruleEntries(directive.Value, "namespace")
	if !ok {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.layer_rule(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitWindowRule(builder *strings.Builder, directive Directive, indent int, report *Report) {
	entries, ok := ruleEntries(directive.Value, "class")
	if !ok {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.window_rule(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitGesture(builder *strings.Builder, directive Directive, indent int, report *Report) {
	fields := splitCommaFields(directive.Value, 5)
	if len(fields) < 3 {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	action := luaQuote(fields[2])
	if fields[2] == "dispatcher" {
		if len(fields) != 5 || fields[3] != "exec" || fields[4] == "" {
			emitUnsupportedDirective(builder, directive, indent, report)
			return
		}
		action = "function() hl.exec_cmd(" + luaQuote(fields[4]) + ") end"
	} else if fields[2] != "workspace" {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	entries := []tableEntry{
		{key: "fingers", value: formatValue(fields[0])},
		{key: "direction", value: luaQuote(fields[1])},
		{key: "action", value: action},
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.gesture(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitPermission(builder *strings.Builder, directive Directive, indent int, report *Report) {
	fields := splitCommaFields(directive.Value, -1)
	if len(fields) != 3 || fields[0] == "" || fields[1] == "" || !isPermissionMode(fields[2]) {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	entries := []tableEntry{
		{key: "binary", value: luaQuote(fields[0])},
		{key: "type", value: luaQuote(fields[1])},
		{key: "mode", value: luaQuote(fields[2])},
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.permission(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func isPermissionMode(value string) bool {
	switch value {
	case "allow", "ask", "deny":
		return true
	default:
		return false
	}
}

func emitBezier(builder *strings.Builder, directive Directive, indent int, report *Report) {
	fields := splitCommaFields(directive.Value, -1)
	if len(fields) != 5 {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.curve(")
	builder.WriteString(luaQuote(fields[0]))
	builder.WriteString(", { type = \"bezier\", points = { { ")
	builder.WriteString(formatValue(fields[1]))
	builder.WriteString(", ")
	builder.WriteString(formatValue(fields[2]))
	builder.WriteString(" }, { ")
	builder.WriteString(formatValue(fields[3]))
	builder.WriteString(", ")
	builder.WriteString(formatValue(fields[4]))
	builder.WriteString(" } } })\n")
	report.AddTranslated(1)
}

func emitAnimation(builder *strings.Builder, directive Directive, indent int, report *Report) {
	fields := splitCommaFields(directive.Value, 5)
	if len(fields) < 4 {
		emitUnsupportedDirective(builder, directive, indent, report)
		return
	}
	entries := []tableEntry{
		{key: "leaf", value: luaQuote(fields[0])},
		{key: "enabled", value: formatBoolish(fields[1])},
		{key: "speed", value: formatValue(fields[2])},
		{key: "bezier", value: luaQuote(fields[3])},
	}
	if len(fields) == 5 && fields[4] != "" {
		entries = append(entries, tableEntry{key: "style", value: luaQuote(fields[4])})
	}
	writeIndent(builder, indent)
	builder.WriteString("hl.animation(")
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
	report.AddTranslated(1)
}

func emitUnsupportedDirective(builder *strings.Builder, directive Directive, indent int, report *Report) {
	emitManualReview(builder, indent, "unsupported directive", originalLine(directive))
	report.AddFlag(directive.Position().File, directive.Position().Line, "unsupported directive")
}

func bindDispatcherExpression(dispatcher string, argument string, mouse bool, ctx *generateContext) (string, bool) {
	dispatcher = strings.ToLower(strings.TrimSpace(dispatcher))
	argument = strings.TrimSpace(argument)
	switch dispatcher {
	case "exec":
		expr, ok := interpolatedStringExpression(argument, ctx)
		if !ok {
			return "", false
		}
		return "hl.dsp.exec_cmd(" + expr + ")", true
	case "global":
		return "hl.dsp.global(" + luaQuote(argument) + ")", true
	case "submap":
		return "hl.dsp.submap(" + luaQuote(argument) + ")", true
	case "resizeactive", "resizewindow":
		if mouse && argument == "" {
			return "hl.dsp.window.resize()", true
		}
		expr, ok := resizeTableExpression(argument)
		return "hl.dsp.window.resize(" + expr + ")", ok
	case "movewindow":
		if mouse && argument == "" {
			return "hl.dsp.window.drag()", true
		}
		direction, ok := directionName(argument)
		return "hl.dsp.window.move({ direction = " + luaQuote(direction) + " })", ok
	case "movefocus":
		return "hl.dsp.focus({ direction = " + luaQuote(argument) + " })", true
	case "workspace":
		return "hl.dsp.focus({ workspace = " + formatDispatcherArgument(argument) + " })", true
	case "movetoworkspace":
		return "hl.dsp.window.move({ workspace = " + formatDispatcherArgument(argument) + " })", true
	case "movetoworkspacesilent":
		return "hl.dsp.window.move({ workspace = " + formatDispatcherArgument(argument) + ", follow = false })", true
	case "togglespecialworkspace":
		return "hl.dsp.workspace.toggle_special(" + luaQuote(argument) + ")", true
	case "killactive", "closewindow":
		return "hl.dsp.window.close()", true
	case "togglefloating":
		return "hl.dsp.window.float({ action = \"toggle\" })", true
	case "fullscreen":
		return fullscreenDispatcherExpression(argument)
	case "fullscreenstate":
		expr, ok := fullscreenStateTableExpression(argument)
		return "hl.dsp.window.fullscreen_state(" + expr + ")", ok
	case "pin":
		return "hl.dsp.window.pin()", true
	case "cyclenext":
		return "hl.dsp.window.cycle_next()", true
	case "bringactivetotop":
		return "hl.dsp.window.bring_to_top()", true
	case "layoutmsg":
		return "hl.dsp.layout(" + luaQuote(argument) + ")", true
	case "pass":
		return "hl.dsp.pass(" + luaQuote(argument) + ")", true
	case "dpms":
		return "hl.dsp.dpms(" + luaQuote(argument) + ")", true
	case "exit":
		return "hl.dsp.exit()", true
	case "pseudo":
		return "hl.dsp.window.pseudo()", true
	case "kill", "forcekillactive":
		return "hl.dsp.window.kill()", true
	case "forcerendererreload":
		return "hl.dsp.force_renderer_reload()", true
	case "forceidle":
		return "hl.dsp.force_idle()", true
	case "togglegroup":
		return "hl.dsp.group.toggle()", true
	case "groupnext":
		return "hl.dsp.group.next()", true
	case "groupprev":
		return "hl.dsp.group.prev()", true
	case "lockgroups":
		return "hl.dsp.group.lock()", true
	case "movecursor":
		return "hl.dsp.cursor.move(" + luaQuote(argument) + ")", true
	case "swapwindow", "swap":
		return "hl.dsp.window.swap({ direction = " + luaQuote(argument) + " })", true
	case "tagwindow", "tag":
		return "hl.dsp.window.tag(" + luaQuote(argument) + ")", true
	case "setprop", "set_prop":
		return "hl.dsp.window.set_prop(" + luaQuote(argument) + ")", true
	case "sendshortcut":
		return "hl.dsp.send_shortcut(" + luaQuote(argument) + ")", true
	case "sendkeystate":
		return "hl.dsp.send_key_state(" + luaQuote(argument) + ")", true
	case "renameworkspace":
		return "hl.dsp.workspace.rename(" + luaQuote(argument) + ")", true
	case "moveworkspacetomonitor":
		return "hl.dsp.workspace.move_to_monitor(" + luaQuote(argument) + ")", true
	case "swapactiveworkspaces":
		return "hl.dsp.workspace.swap_active(" + luaQuote(argument) + ")", true
	default:
		return "", false
	}
}

func interpolatedStringExpression(value string, ctx *generateContext) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return luaQuote(""), true
	}
	var parts []string
	literalStart := 0
	for index := 0; index < len(value); index++ {
		if value[index] != '$' {
			continue
		}
		nameEnd := index + 1
		for nameEnd < len(value) && (value[nameEnd] == '_' || isASCIIAlpha(value[nameEnd]) || isASCIIDigit(value[nameEnd])) {
			nameEnd++
		}
		if nameEnd == index+1 {
			continue
		}
		variable, ok := variableExpression(value[index:nameEnd], ctx)
		if !ok {
			continue
		}
		if index > literalStart {
			parts = append(parts, luaQuote(value[literalStart:index]))
		}
		parts = append(parts, variable)
		literalStart = nameEnd
		index = nameEnd - 1
	}
	if literalStart < len(value) {
		parts = append(parts, luaQuote(value[literalStart:]))
	}
	if len(parts) == 0 {
		return luaQuote(value), true
	}
	return strings.Join(parts, " .. "), true
}

func supportedBindFlags(flags string) bool {
	for _, flag := range flags {
		if !strings.ContainsRune("lertniopmcdgsu", flag) {
			return false
		}
	}
	return true
}

func bindOptions(name string, description string) []tableEntry {
	var options []tableEntry
	flags := strings.TrimPrefix(name, "bind")
	if strings.Contains(flags, "l") {
		options = append(options, tableEntry{key: "locked", value: "true"})
	}
	if strings.Contains(flags, "e") {
		options = append(options, tableEntry{key: "repeating", value: "true"})
	}
	if strings.Contains(flags, "r") {
		options = append(options, tableEntry{key: "release", value: "true"})
	}
	if strings.Contains(flags, "n") {
		options = append(options, tableEntry{key: "non_consuming", value: "true"})
	}
	if strings.Contains(flags, "t") {
		options = append(options, tableEntry{key: "transparent", value: "true"})
	}
	if strings.Contains(flags, "i") {
		options = append(options, tableEntry{key: "ignore_mods", value: "true"})
	}
	if strings.Contains(flags, "o") {
		options = append(options, tableEntry{key: "long_press", value: "true"})
	}
	if strings.Contains(flags, "p") {
		options = append(options, tableEntry{key: "dont_inhibit", value: "true"})
	}
	if strings.Contains(flags, "m") {
		options = append(options, tableEntry{key: "mouse", value: "true"})
	}
	if strings.Contains(flags, "c") {
		options = append(options, tableEntry{key: "click", value: "true"})
	}
	if strings.Contains(flags, "g") {
		options = append(options, tableEntry{key: "drag", value: "true"})
	}
	if strings.Contains(flags, "s") {
		options = append(options, tableEntry{key: "separate", value: "true"})
	}
	if strings.Contains(flags, "u") {
		options = append(options, tableEntry{key: "submap_universal", value: "true"})
	}
	if description != "" {
		options = append(options, tableEntry{key: "desc", value: luaQuote(description)})
	}
	return options
}

func bindKeyExpression(mods string, key string, ctx *generateContext) string {
	tokens := keyTokens(mods, key)
	if len(tokens) == 0 {
		return luaQuote("")
	}
	hasVariable := false
	for _, token := range tokens {
		if strings.HasPrefix(token, "$") {
			if _, ok := variableExpression(token, ctx); !ok {
				return ""
			}
			hasVariable = true
			break
		}
	}
	if !hasVariable {
		return luaQuote(strings.Join(tokens, " + "))
	}
	expr := ""
	literal := ""
	flushLiteral := func() {
		if literal == "" {
			return
		}
		if expr == "" {
			expr = luaQuote(literal)
		} else {
			expr += " .. " + luaQuote(" + "+literal)
		}
		literal = ""
	}
	for _, token := range tokens {
		if literalToken, ok := bindVariableLiteralToken(token, ctx); ok {
			if literal == "" {
				literal = literalToken
			} else {
				literal += " + " + literalToken
			}
			continue
		}
		if variable, ok := variableExpression(token, ctx); ok {
			flushLiteral()
			if expr == "" {
				expr = variable
			} else {
				expr += " .. \" + \" .. " + variable
			}
			continue
		}
		if literal == "" {
			literal = token
		} else {
			literal += " + " + token
		}
	}
	flushLiteral()
	return expr
}

func keyTokens(mods string, key string) []string {
	var tokens []string
	for _, group := range strings.Fields(mods) {
		for _, token := range strings.Split(group, "+") {
			trimmed := strings.TrimSpace(token)
			if trimmed != "" {
				tokens = append(tokens, trimmed)
			}
		}
	}
	key = strings.TrimSpace(key)
	if key != "" {
		tokens = append(tokens, key)
	}
	return normalizeBindTokens(tokens)
}

func normalizeBindTokens(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, normalizeBindToken(token))
	}
	return out
}

func normalizeBindToken(token string) string {
	if normalized, ok := normalizedBindModifier(token); ok {
		return normalized
	}
	return token
}

func normalizedBindModifier(token string) (string, bool) {
	switch strings.ToLower(token) {
	case "ctrl", "control":
		return "CTRL", true
	case "super", "mod4":
		return "SUPER", true
	case "alt", "mod1":
		return "ALT", true
	case "shift":
		return "SHIFT", true
	default:
		return "", false
	}
}

func bindVariableLiteralToken(token string, ctx *generateContext) (string, bool) {
	if !strings.HasPrefix(token, "$") {
		return "", false
	}
	value, ok := ctx.variableValues[strings.TrimPrefix(token, "$")]
	if !ok {
		return "", false
	}
	var tokens []string
	for _, group := range strings.Fields(value) {
		for _, part := range strings.Split(group, "+") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			normalized, ok := normalizedBindModifier(part)
			if !ok {
				return "", false
			}
			tokens = append(tokens, normalized)
		}
	}
	if len(tokens) == 0 {
		return "", false
	}
	return strings.Join(tokens, " + "), true
}

func variableExpression(token string, ctx *generateContext) (string, bool) {
	if !strings.HasPrefix(token, "$") {
		return "", false
	}
	name := strings.TrimPrefix(token, "$")
	variable, ok := ctx.variables[name]
	return variable, ok
}

func luaVariableName(name string) (string, bool) {
	name = strings.TrimSpace(strings.TrimPrefix(name, "$"))
	if !isSafeLuaIdentifier(name) {
		return "", false
	}
	return name, true
}

func ruleEntries(value string, legacySelectorKey string) ([]tableEntry, bool) {
	fields := splitCommaFields(value, -1)
	if len(fields) == 0 {
		return nil, false
	}
	var entries []tableEntry
	var match []tableEntry
	for index, field := range fields {
		// Only a colon after a single key denotes a matcher, not one in "workspace name:...".
		key, rest, hasColon := strings.Cut(field, ":")
		key = strings.TrimSpace(key)
		if hasColon && !strings.ContainsAny(key, " \t") {
			rest = strings.TrimSpace(rest)
			if key == "match" {
				matchKey, matchValue, matchOK := strings.Cut(rest, " ")
				if !matchOK {
					return nil, false
				}
				match = append(match, tableEntry{key: normalizeRuleKey(matchKey), value: luaQuote(strings.TrimSpace(matchValue))})
				continue
			}
			match = append(match, tableEntry{key: normalizeRuleKey(key), value: luaQuote(rest)})
			continue
		}
		if index > 0 && !strings.ContainsAny(field, " \t") {
			match = append(match, tableEntry{key: legacySelectorKey, value: luaQuote(field)})
			continue
		}
		key, ruleValue := ruleAction(field)
		if key == "" {
			return nil, false
		}
		entries = append(entries, tableEntry{key: key, value: ruleValue})
	}
	if len(match) > 0 {
		entries = append(entries, tableEntry{key: "match", nested: match})
	}
	return entries, len(entries) > 0
}

func ruleAction(field string) (string, string) {
	field = strings.TrimSpace(field)
	if field == "" {
		return "", ""
	}
	sep := strings.IndexAny(field, " \t")
	if sep < 0 {
		return normalizeRuleKey(field), "true"
	}
	name := normalizeRuleKey(field[:sep])
	value := strings.TrimSpace(field[sep:])
	if name == "workspace" {
		return name, luaQuote(value)
	}
	switch value {
	case "on", "true", "yes":
		return name, "true"
	case "off", "false", "no":
		return name, "false"
	default:
		return name, formatValue(value)
	}
}

func splitCommaPair(value string) (string, string, bool) {
	before, after, ok := strings.Cut(value, ",")
	key := strings.TrimSpace(before)
	if !ok || key == "" {
		return "", "", false
	}
	return key, strings.TrimSpace(after), true
}

func splitCommaFields(value string, count int) []string {
	var parts []string
	if count > 0 {
		parts = strings.SplitN(value, ",", count)
	} else {
		parts = strings.Split(value, ",")
	}
	fields := make([]string, 0, len(parts))
	for _, part := range parts {
		fields = append(fields, strings.TrimSpace(part))
	}
	return fields
}

func resizeTableExpression(argument string) (string, bool) {
	fields := strings.Fields(argument)
	if len(fields) == 3 && fields[0] == "exact" {
		return "{ x = " + formatValue(fields[1]) + ", y = " + formatValue(fields[2]) + " }", true
	}
	if len(fields) != 2 {
		return "", false
	}
	return "{ x = " + formatValue(fields[0]) + ", y = " + formatValue(fields[1]) + ", relative = true }", true
}

func directionName(argument string) (string, bool) {
	switch strings.TrimSpace(argument) {
	case "l", "left":
		return "left", true
	case "r", "right":
		return "right", true
	case "u", "up":
		return "up", true
	case "d", "down":
		return "down", true
	default:
		return "", false
	}
}

func fullscreenDispatcherExpression(argument string) (string, bool) {
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		return "hl.dsp.window.fullscreen()", true
	}
	if len(fields) > 2 {
		return "", false
	}
	var mode string
	switch fields[0] {
	case "0":
		mode = "fullscreen"
	case "1":
		mode = "maximized"
	default:
		return "", false
	}
	options := "mode = " + luaQuote(mode)
	if len(fields) == 2 {
		switch fields[1] {
		case "toggle", "set", "unset":
			options += ", action = " + luaQuote(fields[1])
		default:
			return "", false
		}
	}
	return "hl.dsp.window.fullscreen({ " + options + " })", true
}

func fullscreenStateTableExpression(argument string) (string, bool) {
	fields := strings.Fields(argument)
	if len(fields) != 2 {
		return "", false
	}
	return "{ internal = " + formatValue(fields[0]) + ", client = " + formatValue(fields[1]) + " }", true
}

func formatDispatcherArgument(argument string) string {
	argument = strings.TrimSpace(argument)
	if argument != "" && argument[0] != '+' && argument[0] != '-' {
		if _, err := strconv.Atoi(argument); err == nil {
			return argument
		}
	}
	return luaQuote(argument)
}

func formatBoolish(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return "true"
	case "0", "false", "no", "off":
		return "false"
	default:
		return formatValue(value)
	}
}

func normalizeWorkspaceRuleKey(key string) string {
	switch strings.TrimSpace(key) {
	case "gapsout":
		return "gaps_out"
	case "gapsin":
		return "gaps_in"
	default:
		return normalizeRuleKey(key)
	}
}

func normalizeRuleKey(key string) string {
	key = strings.TrimSpace(key)
	key = strings.ReplaceAll(key, "-", "_")
	return key
}

func writeIndent(builder *strings.Builder, indent int) {
	builder.WriteString(strings.Repeat(" ", indent))
}

type tableEntry struct {
	key    string
	value  string
	nested []tableEntry
}

func writeInlineTable(builder *strings.Builder, entries []tableEntry) {
	builder.WriteString("{ ")
	for index, entry := range entries {
		if index > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString(formatTableKey(entry.key))
		builder.WriteString(" = ")
		if len(entry.nested) > 0 {
			writeInlineTable(builder, entry.nested)
		} else {
			builder.WriteString(entry.value)
		}
	}
	builder.WriteString(" }")
}

func writeArrayTable(builder *strings.Builder, entries []tableEntry) {
	builder.WriteString("{ ")
	for index, entry := range entries {
		if index > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString(entry.value)
	}
	builder.WriteString(" }")
}

func luaRequirePathForSource(value string, currentFile string, configRoot string) string {
	path := strings.TrimSpace(value)
	if path == "" {
		return ""
	}
	path = expandSourcePath(path, currentFile, configRoot)
	path = strings.TrimSuffix(path, filepath.Ext(path)) + ".lua"
	path = filepath.Clean(path)
	if pathEscapesConfigRoot(path) {
		return ""
	}
	return "./" + filepath.ToSlash(path)
}

func pathEscapesConfigRoot(path string) bool {
	return path == ".." || strings.HasPrefix(path, "../") || filepath.IsAbs(path)
}

func rootRelativeSourceFile(path string) string {
	if path == "" {
		return ""
	}
	for _, prefix := range []string{
		"~/.config/hypr/",
		"$HOME/.config/hypr/",
		"${HOME}/.config/hypr/",
		"${XDG_CONFIG_HOME:-$HOME/.config}/hypr/",
		"$XDG_CONFIG_HOME/hypr/",
		"${XDG_CONFIG_HOME}/hypr/",
	} {
		if trimmed, ok := strings.CutPrefix(path, prefix); ok {
			return trimmed
		}
	}
	hyprConfigMarker := "/.config/hypr/"
	if _, after, ok := strings.Cut(path, hyprConfigMarker); ok {
		return after
	}
	return path
}

func expandSourcePath(path string, currentFile string, configRoot string) string {
	for _, prefix := range []string{
		"~/.config/hypr/",
		"$HOME/.config/hypr/",
		"${HOME}/.config/hypr/",
		"${XDG_CONFIG_HOME:-$HOME/.config}/hypr/",
		"$XDG_CONFIG_HOME/hypr/",
		"${XDG_CONFIG_HOME}/hypr/",
	} {
		if trimmed, ok := strings.CutPrefix(path, prefix); ok {
			return trimmed
		}
	}
	hyprConfigMarker := "/.config/hypr/"
	if _, after, ok := strings.Cut(path, hyprConfigMarker); ok {
		return after
	}
	if filepath.IsAbs(path) {
		if configRoot == "" || configRoot == "." {
			return path
		}
		relative, err := filepath.Rel(configRoot, path)
		if err != nil {
			return path
		}
		return relative
	}
	if currentFile == "" {
		return path
	}
	currentFile = rootRelativeSourceFile(currentFile)
	if configRoot != "" && filepath.IsAbs(currentFile) {
		if relative, err := filepath.Rel(configRoot, currentFile); err == nil {
			currentFile = relative
		}
	}
	joined := filepath.Join(filepath.Dir(currentFile), path)
	if _, after, ok := strings.Cut(joined, hyprConfigMarker); ok {
		return after
	}
	return joined
}
