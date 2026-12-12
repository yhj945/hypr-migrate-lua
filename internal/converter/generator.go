package converter

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxInlineRuleWidth = 100

type generateContext struct {
	variables       map[string]string
	variableValues  map[string]string
	activeSubmap    string
	activeSubmapPad int
	configRoot      string
}

func generate(nodes []Node, configRoot string) (string, Report) {
	var builder strings.Builder
	var report Report
	ctx := generateContext{
		variables:      map[string]string{},
		variableValues: map[string]string{},
		configRoot:     filepath.Clean(configRoot),
	}
	for _, node := range nodes {
		indent := 0
		if ctx.activeSubmap != "" {
			if directive, ok := node.(Directive); !ok || directive.Name != "submap" {
				indent = ctx.activeSubmapPad + 4
			}
		}
		emitNode(&builder, node, indent, &report, &ctx)
	}
	if ctx.activeSubmap != "" {
		closeActiveSubmap(&builder, &ctx)
	}
	return builder.String(), report
}

func emitNode(builder *strings.Builder, node Node, indent int, report *Report, ctx *generateContext) {
	switch n := node.(type) {
	case Comment:
		builder.WriteString(strings.Repeat(" ", indent))
		builder.WriteString(strings.Replace(n.Text, "#", "--", 1))
		builder.WriteByte('\n')
	case Blank:
		builder.WriteByte('\n')
	case Variable:
		builder.WriteString(strings.Repeat(" ", indent))
		emitVariable(builder, n, report, ctx)
	case KeyValue:
		emitTopLevelKeyValue(builder, n, indent, report)
	case Section:
		if emitSpecialSection(builder, n, indent, report, ctx) {
			return
		}
		if !isConfigSection(n) {
			emitUnsupportedSection(builder, n, indent, report)
			return
		}
		builder.WriteString(strings.Repeat(" ", indent))
		builder.WriteString("hl.config({\n")
		emitSection(builder, n, indent+4, report)
		builder.WriteString(strings.Repeat(" ", indent))
		builder.WriteString("})\n")
		report.AddTranslated(1)
	case Directive:
		emitDirective(builder, n, indent, report, ctx)
	}
}

func emitTopLevelKeyValue(builder *strings.Builder, keyValue KeyValue, indent int, report *Report) {
	emitManualReview(builder, indent, "unsupported top-level key/value", originalLine(keyValue))
	report.AddFlag(keyValue.Position().File, keyValue.Position().Line, "unsupported top-level key/value")
}

func emitSection(builder *strings.Builder, section Section, indent int, report *Report) {
	pad := strings.Repeat(" ", indent)
	builder.WriteString(pad)
	builder.WriteString(formatTableKey(section.Name))
	builder.WriteString(" = {\n")
	entries := sectionEntries(section.Body, report)
	writeTableEntries(builder, entries, indent+4)
	builder.WriteString(pad)
	builder.WriteString("},\n")
}

func isConfigSection(section Section) bool {
	return configNodesOnly(section.Body)
}

func configNodesOnly(nodes []Node) bool {
	for _, child := range nodes {
		switch n := child.(type) {
		case KeyValue, Comment, Blank:
		case Section:
			if !sectionHasEntries(n.Body) || !configNodesOnly(n.Body) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func sectionHasEntries(nodes []Node) bool {
	for _, child := range nodes {
		switch n := child.(type) {
		case KeyValue:
			return true
		case Section:
			if sectionHasEntries(n.Body) {
				return true
			}
		}
	}
	return false
}

func emitSpecialSection(builder *strings.Builder, section Section, indent int, report *Report, ctx *generateContext) bool {
	switch {
	case section.Name == "device" || strings.HasPrefix(section.Name, "device:"):
		emitDeviceSection(builder, section, indent, report)
		return true
	case section.Name == "monitorv2":
		emitMonitorV2Section(builder, section, indent, report)
		return true
	case section.Name == "animations":
		emitAnimationsSection(builder, section, indent, report, ctx)
		return true
	case section.Name == "plugin" && pluginSubsectionsOnly(section.Body):
		emitPluginSection(builder, section, indent, report)
		return true
	case section.Name == "windowrule" || section.Name == "windowrulev2":
		emitRuleSection(builder, section, indent, report, "hl.window_rule", false)
		return true
	case section.Name == "layerrule":
		emitRuleSection(builder, section, indent, report, "hl.layer_rule", false)
		return true
	case section.Name == "workspace":
		emitRuleSection(builder, section, indent, report, "hl.workspace_rule", true)
		return true
	default:
		return false
	}
}

func pluginSubsectionsOnly(nodes []Node) bool {
	hasSection := false
	for _, child := range nodes {
		switch child.(type) {
		case Section:
			hasSection = true
		case Comment, Blank:
		default:
			return false
		}
	}
	return hasSection
}

func emitPluginSection(builder *strings.Builder, section Section, indent int, report *Report) {
	for _, child := range section.Body {
		plugin, ok := child.(Section)
		if !ok {
			continue
		}
		if !isConfigSection(plugin) {
			emitUnsupportedSection(builder, plugin, indent, report)
			continue
		}
		if hasUnsupportedPluginDuplicates(plugin) {
			emitManualReview(builder, indent, "duplicate plugin key", originalSection(plugin))
			report.AddFlag(plugin.Position().File, plugin.Position().Line, "duplicate plugin key")
			continue
		}

		var configEntries []tableEntry
		var buttons []KeyValue
		for _, pluginChild := range plugin.Body {
			if keyValue, ok := pluginChild.(KeyValue); ok && plugin.Name == "hyprbars" && keyValue.Key == "hyprbars-button" {
				buttons = append(buttons, keyValue)
				continue
			}
			switch n := pluginChild.(type) {
			case KeyValue:
				appendConfigEntry(&configEntries, strings.Split(n.Key, "."), formatConfigValue(n.Value))
				report.AddTranslated(1)
			case Section:
				configEntries = append(configEntries, tableEntry{key: n.Name, nested: sectionEntries(n.Body, report)})
			}
		}

		accessor := "hl.plugin." + plugin.Name
		if !isSafeLuaIdentifier(plugin.Name) {
			accessor = "hl.plugin[" + luaQuote(plugin.Name) + "]"
		}
		writeIndent(builder, indent)
		builder.WriteString("if ")
		builder.WriteString(accessor)
		builder.WriteString(" ~= nil then\n")
		if len(configEntries) > 0 {
			writeIndent(builder, indent+4)
			builder.WriteString("hl.config({\n")
			writeIndent(builder, indent+8)
			builder.WriteString("plugin = {\n")
			writeIndent(builder, indent+12)
			builder.WriteString(formatTableKey(plugin.Name))
			builder.WriteString(" = {\n")
			writeTableEntries(builder, configEntries, indent+16)
			writeIndent(builder, indent+12)
			builder.WriteString("},\n")
			writeIndent(builder, indent+8)
			builder.WriteString("},\n")
			writeIndent(builder, indent+4)
			builder.WriteString("})\n")
		}
		for _, button := range buttons {
			entries, ok := hyprbarsButtonEntries(button.Value)
			if !ok {
				emitManualReview(builder, indent+4, "unsupported hyprbars button", originalLine(button))
				report.AddFlag(button.Position().File, button.Position().Line, "unsupported hyprbars button")
				continue
			}
			emitTableCall(builder, indent+4, accessor+".add_button", entries)
			report.AddTranslated(1)
		}
		writeIndent(builder, indent)
		builder.WriteString("end\n")
		report.AddTranslated(1)
	}
}

func hasUnsupportedPluginDuplicates(section Section) bool {
	seen := map[string]bool{}
	var visit func([]Node, string) bool
	visit = func(nodes []Node, prefix string) bool {
		for _, child := range nodes {
			switch n := child.(type) {
			case KeyValue:
				path := prefix + n.Key
				if section.Name == "hyprbars" && n.Key == "hyprbars-button" {
					continue
				}
				if seen[path] {
					return true
				}
				seen[path] = true
			case Section:
				if visit(n.Body, prefix+n.Name+".") {
					return true
				}
			}
		}
		return false
	}
	return visit(section.Body, "")
}

func hyprbarsButtonEntries(value string) ([]tableEntry, bool) {
	fields := splitCommaFields(value, -1)
	if len(fields) != 4 && len(fields) != 5 {
		return nil, false
	}
	for _, field := range fields {
		if field == "" {
			return nil, false
		}
	}
	entries := []tableEntry{
		{key: "bg_color", value: formatValue(fields[0])},
		{key: "size", value: formatValue(fields[1])},
		{key: "icon", value: formatValue(fields[2])},
		{key: "action", value: formatValue(fields[3])},
	}
	if len(fields) == 5 {
		entries = append(entries, tableEntry{key: "fg_color", value: formatValue(fields[4])})
	}
	return entries, true
}

func emitDeviceSection(builder *strings.Builder, section Section, indent int, report *Report) {
	entries, ok := simpleSectionEntries(section)
	if !ok {
		emitUnsupportedSection(builder, section, indent, report)
		return
	}
	if name, ok := strings.CutPrefix(section.Name, "device:"); ok {
		entries = prependEntry(entries, tableEntry{key: "name", value: luaQuote(strings.TrimSpace(name))})
	}
	if !hasEntry(entries, "name") {
		emitUnsupportedSection(builder, section, indent, report)
		return
	}
	emitTableCall(builder, indent, "hl.device", entries)
	report.AddTranslated(1)
}

func emitMonitorV2Section(builder *strings.Builder, section Section, indent int, report *Report) {
	entries, ok := simpleSectionEntries(section)
	if !ok || !hasEntry(entries, "output") {
		emitUnsupportedSection(builder, section, indent, report)
		return
	}
	emitTableCall(builder, indent, "hl.monitor", entries)
	report.AddTranslated(1)
}

func emitAnimationsSection(builder *strings.Builder, section Section, indent int, report *Report, ctx *generateContext) {
	var configEntries []tableEntry
	var directives []Directive
	for _, child := range section.Body {
		switch n := child.(type) {
		case KeyValue:
			appendConfigEntry(&configEntries, strings.Split(n.Key, "."), formatConfigValue(n.Value))
			report.AddTranslated(1)
		case Directive:
			if n.Name != "bezier" && n.Name != "animation" {
				emitUnsupportedSection(builder, section, indent, report)
				return
			}
			directives = append(directives, n)
		case Comment, Blank:
		default:
			emitUnsupportedSection(builder, section, indent, report)
			return
		}
	}
	if len(configEntries) > 0 {
		builder.WriteString(strings.Repeat(" ", indent))
		builder.WriteString("hl.config({\n")
		writeIndent(builder, indent+4)
		builder.WriteString("animations = {\n")
		writeTableEntries(builder, configEntries, indent+8)
		writeIndent(builder, indent+4)
		builder.WriteString("},\n")
		builder.WriteString(strings.Repeat(" ", indent))
		builder.WriteString("})\n")
	}
	for _, directive := range directives {
		emitDirective(builder, directive, indent, report, ctx)
	}
}

func emitRuleSection(builder *strings.Builder, section Section, indent int, report *Report, functionName string, workspace bool) {
	entries, inferredSize, ok := ruleSectionEntries(section, workspace)
	if !ok {
		emitUnsupportedSection(builder, section, indent, report)
		return
	}
	if ruleNeedsMultiline(functionName, entries, indent, inferredSize) {
		writeIndent(builder, indent)
		builder.WriteString(functionName)
		builder.WriteString("({\n")
		writeRuleTableEntries(builder, entries, indent+4, inferredSize)
		writeIndent(builder, indent)
		builder.WriteString("})\n")
	} else {
		emitTableCall(builder, indent, functionName, entries)
	}
	if inferredSize != nil {
		report.AddFlag(inferredSize.position.File, inferredSize.position.Line, "inferred missing window-rule size height; review generated TODO")
	}
	report.AddTranslated(1)
}

func ruleNeedsMultiline(functionName string, entries []tableEntry, indent int, inferredSize *sizeInference) bool {
	if inferredSize != nil {
		return true
	}
	if len(entries) > 2 {
		for _, entry := range entries {
			if len(entry.nested) > 0 {
				return true
			}
		}
	}
	var inline strings.Builder
	inline.WriteString(functionName)
	inline.WriteByte('(')
	writeInlineTable(&inline, entries)
	inline.WriteByte(')')
	return indent+utf8.RuneCountInString(inline.String()) > maxInlineRuleWidth
}

type sizeInference struct {
	entryIndex int
	position   Position
	width      string
	height     string
}

func ruleSectionEntries(section Section, workspace bool) ([]tableEntry, *sizeInference, bool) {
	var entries []tableEntry
	var inferredSize *sizeInference
	matchIndex := -1
	for _, child := range section.Body {
		switch n := child.(type) {
		case KeyValue:
			key := n.Key
			if strings.HasPrefix(key, "match:") {
				matchIndex = appendMatchEntry(&entries, matchIndex, strings.TrimPrefix(key, "match:"), n.Value)
				continue
			}
			if workspace {
				key = normalizeWorkspaceRuleKey(key)
			} else {
				key = normalizeRuleKey(key)
				if key == "size" && len(strings.Fields(n.Value)) == 1 {
					width := strings.TrimSpace(n.Value)
					height := inferredSizeHeight(width)
					inferredSize = &sizeInference{
						entryIndex: len(entries),
						position:   n.Position(),
						width:      width,
						height:     height,
					}
					entries = append(entries, tableEntry{key: key, value: "{ " + luaQuote(width) + ", " + luaQuote(height) + " }"})
					continue
				}
			}
			var value string
			switch key {
			case "animation", "workspace":
				value = luaQuote(n.Value)
			case "border_size":
				value = formatValue(n.Value)
			default:
				value = formatBoolish(n.Value)
			}
			entries = append(entries, tableEntry{key: key, value: value})
		case Directive:
			if !workspace || n.Name != "workspace" {
				return nil, nil, false
			}
			entries = append(entries, tableEntry{key: "workspace", value: formatValue(n.Value)})
		case Comment, Blank:
		default:
			return nil, nil, false
		}
	}
	return entries, inferredSize, len(entries) > 0
}

func inferredSizeHeight(width string) string {
	height := strings.NewReplacer("monitor_w", "monitor_h", "window_w", "window_h").Replace(width)
	if height == width {
		return "window_h"
	}
	return height
}

func writeRuleTableEntries(builder *strings.Builder, entries []tableEntry, indent int, inferredSize *sizeInference) {
	pad := strings.Repeat(" ", indent)
	for index, entry := range entries {
		if inferredSize != nil && index == inferredSize.entryIndex {
			builder.WriteString(pad)
			builder.WriteString("-- TODO: inferred missing size height ")
			builder.WriteString(luaQuote(inferredSize.height))
			builder.WriteString(" from width ")
			builder.WriteString(luaQuote(inferredSize.width))
			builder.WriteString("; review before use\n")
		}
		builder.WriteString(pad)
		builder.WriteString(formatTableKey(entry.key))
		builder.WriteString(" = ")
		if len(entry.nested) > 0 {
			builder.WriteString("{\n")
			writeTableEntries(builder, entry.nested, indent+4)
			builder.WriteString(pad)
			builder.WriteString("}")
		} else {
			builder.WriteString(entry.value)
		}
		builder.WriteString(",\n")
	}
}

func appendMatchEntry(entries *[]tableEntry, matchIndex int, key string, value string) int {
	match := tableEntry{key: normalizeRuleKey(key), value: luaQuote(strings.TrimSpace(value))}
	if matchIndex == -1 {
		*entries = append(*entries, tableEntry{key: "match", nested: []tableEntry{match}})
		return len(*entries) - 1
	}
	(*entries)[matchIndex].nested = append((*entries)[matchIndex].nested, match)
	return matchIndex
}

func simpleSectionEntries(section Section) ([]tableEntry, bool) {
	var entries []tableEntry
	for _, child := range section.Body {
		switch n := child.(type) {
		case KeyValue:
			entries = append(entries, tableEntry{key: normalizeRuleKey(n.Key), value: formatValue(n.Value)})
		case Comment, Blank:
		default:
			return nil, false
		}
	}
	return entries, len(entries) > 0
}

func emitUnsupportedSection(builder *strings.Builder, section Section, indent int, report *Report) {
	emitManualReview(builder, indent, "unsupported section", originalSection(section))
	report.AddFlag(section.Position().File, section.Position().Line, "unsupported section")
}

func emitManualReview(builder *strings.Builder, indent int, reason string, original string) {
	writeIndent(builder, indent)
	builder.WriteString("-- TODO: manual review — ")
	builder.WriteString(reason)
	builder.WriteByte('\n')
	for _, line := range strings.Split(original, "\n") {
		if line == "" {
			continue
		}
		writeIndent(builder, indent)
		builder.WriteString("-- ")
		builder.WriteString(line)
		builder.WriteByte('\n')
	}
}

func originalLine(node interface{ Raw() string }) string {
	return strings.TrimRight(node.Raw(), "\r\n")
}

func originalSection(section Section) string {
	var lines []string
	appendOriginalSectionLines(&lines, section)
	return strings.Join(lines, "\n")
}

func appendOriginalSectionLines(lines *[]string, section Section) {
	if line := originalLine(section); line != "" {
		*lines = append(*lines, line)
	}
	for _, child := range section.Body {
		switch n := child.(type) {
		case Section:
			appendOriginalSectionLines(lines, n)
		case interface{ Raw() string }:
			if line := originalLine(n); line != "" {
				*lines = append(*lines, line)
			}
		}
	}
	if strings.TrimSpace(section.End) != "" {
		*lines = append(*lines, strings.TrimRight(section.End, "\r\n"))
	}
}

func emitTableCall(builder *strings.Builder, indent int, functionName string, entries []tableEntry) {
	writeIndent(builder, indent)
	builder.WriteString(functionName)
	builder.WriteByte('(')
	writeInlineTable(builder, entries)
	builder.WriteString(")\n")
}

func prependEntry(entries []tableEntry, entry tableEntry) []tableEntry {
	result := make([]tableEntry, 0, len(entries)+1)
	result = append(result, entry)
	result = append(result, entries...)
	return result
}

func hasEntry(entries []tableEntry, key string) bool {
	for _, entry := range entries {
		if entry.key == key {
			return true
		}
	}
	return false
}

func sectionEntries(nodes []Node, report *Report) []tableEntry {
	var entries []tableEntry
	for _, child := range nodes {
		switch n := child.(type) {
		case KeyValue:
			appendConfigEntry(&entries, strings.Split(n.Key, "."), formatConfigValue(n.Value))
			report.AddTranslated(1)
		case Section:
			entries = append(entries, tableEntry{key: n.Name, nested: sectionEntries(n.Body, report)})
		case Comment, Blank:
		}
	}
	return entries
}

func appendConfigEntry(entries *[]tableEntry, path []string, value string) {
	if len(path) == 0 || path[0] == "" {
		return
	}
	if len(path) == 1 {
		*entries = append(*entries, tableEntry{key: path[0], value: value})
		return
	}
	for index := range *entries {
		if (*entries)[index].key == path[0] && (*entries)[index].value == "" {
			appendConfigEntry(&(*entries)[index].nested, path[1:], value)
			return
		}
	}
	nested := []tableEntry{}
	appendConfigEntry(&nested, path[1:], value)
	*entries = append(*entries, tableEntry{key: path[0], nested: nested})
}

func writeTableEntries(builder *strings.Builder, entries []tableEntry, indent int) {
	pad := strings.Repeat(" ", indent)
	for _, entry := range entries {
		builder.WriteString(pad)
		builder.WriteString(formatTableKey(entry.key))
		builder.WriteString(" = ")
		if len(entry.nested) > 0 {
			builder.WriteString("{\n")
			writeTableEntries(builder, entry.nested, indent+4)
			builder.WriteString(pad)
			builder.WriteString("}")
		} else {
			builder.WriteString(entry.value)
		}
		builder.WriteString(",\n")
	}
}

func formatConfigValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "on":
		return "true"
	case "no", "off":
		return "false"
	default:
		return formatValue(value)
	}
}

func formatValue(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "true" || trimmed == "false" {
		return trimmed
	}
	if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return trimmed
	}
	return luaQuote(trimmed)
}

func luaQuote(value string) string {
	var builder strings.Builder
	builder.WriteByte('"')
	for _, char := range value {
		switch char {
		case '\\':
			builder.WriteString("\\\\")
		case '"':
			builder.WriteString("\\\"")
		case '\n':
			builder.WriteString("\\n")
		case '\r':
			builder.WriteString("\\r")
		case '\t':
			builder.WriteString("\\t")
		default:
			if char < 0x20 {
				builder.WriteString("\\")
				builder.WriteString(strconv.Itoa(int(char)))
			} else {
				builder.WriteRune(char)
			}
		}
	}
	builder.WriteByte('"')
	return builder.String()
}

func formatTableKey(name string) string {
	if isSafeLuaIdentifier(name) {
		return name
	}
	return "[" + luaQuote(name) + "]"
}

func isSafeLuaIdentifier(name string) bool {
	if name == "" || luaKeywords[name] {
		return false
	}
	for i := 0; i < len(name); i++ {
		char := name[i]
		if i == 0 {
			if char != '_' && !isASCIIAlpha(char) {
				return false
			}
			continue
		}
		if char != '_' && !isASCIIAlpha(char) && !isASCIIDigit(char) {
			return false
		}
	}
	return true
}

func isASCIIAlpha(char byte) bool {
	return (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z')
}

func isASCIIDigit(char byte) bool {
	return char >= '0' && char <= '9'
}

var luaKeywords = map[string]bool{
	"and":      true,
	"break":    true,
	"do":       true,
	"else":     true,
	"elseif":   true,
	"end":      true,
	"false":    true,
	"for":      true,
	"function": true,
	"goto":     true,
	"if":       true,
	"in":       true,
	"local":    true,
	"nil":      true,
	"not":      true,
	"or":       true,
	"repeat":   true,
	"return":   true,
	"then":     true,
	"true":     true,
	"until":    true,
	"while":    true,
}
