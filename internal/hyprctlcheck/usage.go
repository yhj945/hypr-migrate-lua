package hyprctlcheck

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Usage describes the evidence that a finding belongs to the current configuration.
type Usage string

const (
	UsageCurrent        Usage = "current config"
	UsageInactivePlugin Usage = "inactive plugin"
	UsageLegacy         Usage = "old config"
	UsageTest           Usage = "test example"
	UsageUnknown        Usage = "usage unknown"
)

var (
	literalLuaImport = regexp.MustCompile("^[ \t]*(?:(?:local[ \t]+)?[A-Za-z_][A-Za-z0-9_]*[ \t]*=[ \t]*|return[ \t]+)?(require|dofile)[ \t]*\\([ \t]*(?:\"([^\"\\\\]+)\"|'([^'\\\\]+)')[ \t]*\\)[ \t]*;?[ \t]*$")
	legacySource     = regexp.MustCompile("^[ \t]*source[ \t]*=[ \t]*(.+)$")
	pluginCall       = regexp.MustCompile("^[ \t]*hl\\.plugin\\.([A-Za-z_][A-Za-z0-9_]*)\\.[A-Za-z_][A-Za-z0-9_]*[ \t]*\\(")
	luaString        = regexp.MustCompile("'(?:\\\\.|[^'\\\\])*'|\"(?:\\\\.|[^\"\\\\])*\"")
	luaExec          = regexp.MustCompile("\\bhl\\.(?:dsp\\.)?exec_(?:cmd|raw)[ \t]*\\(")
	confExec         = regexp.MustCompile("^[ \t]*(?:(?:exec(?:-once|-shutdown)?|execr(?:-once)?|on-timeout|on-resume|[a-z_]*lock_cmd|(?:before|after)_sleep_cmd)[ \t]*=|bind[a-z]*[ \t]*=.*,[ \t]*exec[ \t]*,)")
)

func classify(files map[string][]byte, configHome string, runtime RuntimeEvidence, findings []Finding) {
	entry := "hypr/hyprland.lua"
	if runtime.ConfigPath != "" {
		entry = relativeFile(configHome, runtime.ConfigPath)
	}
	current := reachableConfig(files, configHome, entry)
	legacy := map[string]bool{}
	if current[entry] && path.Ext(entry) == ".lua" {
		legacy = reachableConfig(files, configHome, "hypr/hyprland.conf")
	}
	pluginEvidence := runtime.ConfigPath != "" && current[entry] && path.Ext(entry) == ".lua" && runtime.LoadedPlugins != nil

	const idleConfig = "hypr/hypridle.conf"
	if _, exists := files[idleConfig]; exists {
		current[idleConfig] = true
	}

	currentScripts := scriptReferences(files, configHome, current)
	legacyScripts := scriptReferences(files, configHome, legacy)
	for i := range findings {
		f := &findings[i]
		switch {
		case current[f.Path]:
			f.Usage = UsageCurrent
			if f.Path == idleConfig {
				f.UsageReason = "Default application configuration in the scanned tree."
			} else {
				f.UsageReason = "Reachable from the selected Hyprland configuration entry."
			}
			if name := pluginAtLine(f, files); name != "" {
				switch {
				case !pluginEvidence:
					f.Usage, f.UsageReason = UsageUnknown, "Cannot verify whether the "+name+" plugin is loaded."
				case runtime.LoadedPlugins[name]:
					f.UsageReason = "The " + name + " plugin is loaded in the selected Hyprland session."
				case len(runtime.LoadedPlugins) == 0 || name == "hyprbars" || name == "hyprexpo":
					f.Usage, f.UsageReason = UsageInactivePlugin, "The "+name+" plugin is not loaded in the selected Hyprland session."
				default:
					f.Usage, f.UsageReason = UsageUnknown, "Could not match the "+name+" Lua namespace to a loaded plugin."
				}
			}
		case currentScripts[f.Path]:
			f.Usage, f.UsageReason = UsageCurrent, "A current configuration command contains a literal reference to this script."
		case isTestExample(f.Path):
			f.Usage, f.UsageReason = UsageTest, "Found in a conventional test file or fixture directory."
		case legacy[f.Path]:
			f.Usage, f.UsageReason = UsageLegacy, "Sourced by the former hyprland.conf entry."
		case legacyScripts[f.Path]:
			f.Usage, f.UsageReason = UsageLegacy, "Literal references were found only in the former hyprland.conf source chain."
		default:
			f.Usage, f.UsageReason = UsageUnknown, "No current configuration reference or other usage evidence was found."
		}
	}
}

func reachableConfig(files map[string][]byte, configHome, entry string) map[string]bool {
	reachable := make(map[string]bool)
	var visit func(string)
	visit = func(file string) {
		if _, exists := files[file]; !exists || reachable[file] {
			return
		}
		reachable[file] = true
		ext := path.Ext(file)
		var blockEnd string
		for _, line := range strings.Split(string(files[file]), "\n") {
			line = withoutComments(strings.TrimSuffix(line, "\r"), ext, &blockEnd)
			switch ext {
			case ".lua":
				match := literalLuaImport.FindStringSubmatch(line)
				if match != nil {
					visit(resolveLuaImport(files, configHome, entry, match[1], match[2]+match[3]))
				}
			case ".conf":
				match := legacySource.FindStringSubmatch(line)
				if match != nil {
					target := strings.Trim(strings.TrimSpace(match[1]), "\"'")
					if !strings.ContainsAny(target, "$*?[]") {
						target = resolveConfigReference(configHome, path.Dir(file), target)
						if path.Ext(target) == ".conf" && strings.HasPrefix(target, "hypr/") {
							visit(target)
						}
					}
				}
			}
		}
	}
	visit(entry)
	return reachable
}

func resolveLuaImport(files map[string][]byte, configHome, entry, kind, target string) string {
	if target == "" || strings.ContainsAny(target, "$*?[]") {
		return ""
	}
	if kind == "dofile" {
		// A relative Lua dofile path uses the compositor's working directory.
		if !filepath.IsAbs(target) {
			return ""
		}
		return relativeFile(configHome, target)
	}
	base := resolveConfigReference(configHome, path.Dir(entry), target)
	if base == "" || !strings.HasPrefix(base, "hypr/") {
		return ""
	}
	if strings.HasSuffix(base, ".lua") {
		return base
	}
	if !strings.Contains(target, "/") {
		base = path.Join(path.Dir(entry), strings.ReplaceAll(target, ".", "/"))
	}
	direct, init := base+".lua", path.Join(base, "init.lua")
	_, foundDirect := files[direct]
	_, foundInit := files[init]
	if foundDirect && !foundInit {
		return direct
	}
	if foundInit && !foundDirect {
		return init
	}
	return ""
}

func resolveConfigReference(configHome, dir, target string) string {
	if filepath.IsAbs(target) {
		return relativeFile(configHome, target)
	}
	if rest, ok := strings.CutPrefix(target, "~/"); ok {
		home, _ := os.UserHomeDir()
		if home != "" {
			return relativeFile(configHome, filepath.Join(home, filepath.FromSlash(rest)))
		}
		return ""
	}
	return path.Join(dir, target)
}

func relativeFile(configHome, target string) string {
	relative, err := filepath.Rel(configHome, target)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(relative)
}

func scriptReferences(files map[string][]byte, configHome string, configFiles map[string]bool) map[string]bool {
	tokens := []string{filepath.ToSlash(configHome), "$XDG_CONFIG_HOME", "${XDG_CONFIG_HOME}"}
	if home, _ := os.UserHomeDir(); filepath.Join(home, ".config") == configHome {
		tokens = append(tokens, "~/.config", "$HOME/.config", "${HOME}/.config")
	}
	for i, token := range tokens {
		tokens[i] = regexp.QuoteMeta(token)
	}
	scriptPath := regexp.MustCompile("(^|[ \t\"'=,(;&|])(?:" + strings.Join(tokens, "|") + ")/(hypr/custom/scripts/[A-Za-z0-9_./-]+)(?:$|[ \t\"',);&|])")
	refs := make(map[string]bool)
	for file := range configFiles {
		var blockEnd string
		for _, line := range strings.Split(string(files[file]), "\n") {
			line = withoutComments(strings.TrimSuffix(line, "\r"), path.Ext(file), &blockEnd)
			command := luaExec
			if path.Ext(file) == ".conf" {
				command = confExec
			}
			start := command.FindStringIndex(line)
			if start == nil {
				continue
			}
			for _, match := range scriptPath.FindAllStringSubmatch(line[start[1]:], -1) {
				relative := path.Clean(match[2])
				if strings.HasPrefix(relative, "hypr/custom/scripts/") {
					refs[relative] = true
				}
			}
		}
	}
	return refs
}

func pluginAtLine(f *Finding, files map[string][]byte) string {
	if path.Ext(f.Path) != ".lua" {
		return ""
	}
	var name, blockEnd string
	depth := 0
	for i, line := range strings.Split(string(files[f.Path]), "\n") {
		line = withoutComments(strings.TrimSuffix(line, "\r"), ".lua", &blockEnd)
		if name == "" {
			match := pluginCall.FindStringSubmatch(line)
			if match != nil {
				name = match[1]
			}
		}
		if i+1 == f.Line {
			return name
		}
		if name != "" {
			code := luaString.ReplaceAllString(line, "")
			depth += strings.Count(code, "(") - strings.Count(code, ")")
			if depth <= 0 {
				name, depth = "", 0
			}
		}
	}
	return ""
}

func isTestExample(file string) bool {
	for _, dir := range strings.Split(path.Dir(file), "/") {
		switch dir {
		case "test", "tests", "testdata", "fixtures":
			return true
		}
	}
	name := path.Base(file)
	stem := strings.TrimSuffix(name, path.Ext(name))
	return stem == "test" || strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, "_test") ||
		strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec")
}
