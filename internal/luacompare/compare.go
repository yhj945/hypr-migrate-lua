// Package luacompare checks for declarations that may be lost when changing
// Hyprland entrypoints. It never loads Lua into a VM or contacts the compositor.
package luacompare

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const Extension = "custom/hypr-migrate.lua"

var errLinkedCustom = errors.New("custom is a symlink")

// ExtensionExists checks the user-managed file without following links to
// unrelated dotfiles. Rollback must never restore a loader with a missing dependency.
func ExtensionExists(configRoot string) (bool, error) {
	path := filepath.Join(configRoot, Extension)
	dir, err := os.Lstat(filepath.Dir(path))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if dir.Mode()&os.ModeSymlink != 0 {
		return false, errLinkedCustom
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", path)
	}
	return true, nil
}

const (
	window = iota
	binding
	callback
	startup
	plugin
)

var labels = [...]string{"Window rules", "Keybindings", "Event callbacks", "Autostart entries", "Plugin settings"}

type declaration struct {
	kind                             int
	name, signature, location, scope string
}

type inventory struct {
	output       *os.Root
	submap       string
	declarations []declaration
	visited      map[string]bool
	notes        []string
}

type Report struct {
	HasExtension       bool
	HasCurrent         bool
	Warnings           []string
	current, candidate [len(labels)]int
}

func (r Report) Print(w io.Writer) {
	fmt.Fprintln(w, "Static Lua comparison (current -> candidate)")
	if !r.HasCurrent {
		fmt.Fprintln(w, "No current hyprland.lua; first installation.")
	}
	if r.HasExtension {
		fmt.Fprintln(w, "Candidate includes local extension:", Extension)
	}
	for i, label := range labels {
		fmt.Fprintf(w, "%s: %d -> %d\n", label, r.current[i], r.candidate[i])
	}
	for _, warning := range r.Warnings {
		fmt.Fprintln(w, "[review]", warning)
	}
	fmt.Fprintln(w, "Static declarations only. Review custom code and runtime behavior separately.")
}

func Compare(configRoot, outputRoot string) (Report, error) {
	var r Report
	config, err := os.OpenRoot(configRoot)
	if err != nil {
		return r, err
	}
	defer config.Close()
	output, err := os.OpenRoot(outputRoot)
	if err != nil {
		return r, err
	}
	defer output.Close()

	var current inventory
	candidate := inventory{output: output}
	err = current.visit(config, "hyprland.lua")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return r, fmt.Errorf("read current Lua: %w", err)
	}
	r.HasCurrent = err == nil
	if err := candidate.visit(output, "hyprland.lua"); err != nil {
		return r, fmt.Errorf("read candidate hyprland.lua: %w", err)
	}
	r.HasExtension, err = ExtensionExists(configRoot)
	if errors.Is(err, errLinkedCustom) {
		candidate.notes = append(candidate.notes, "skipping "+Extension+" because "+err.Error())
	} else if err != nil {
		return r, fmt.Errorf("check local extension: %w", err)
	} else if r.HasExtension {
		if err := candidate.visit(config, Extension); err != nil {
			return r, fmt.Errorf("read local extension %s: %w", Extension, err)
		}
	}
	for _, note := range current.notes {
		r.Warnings = append(r.Warnings, "current "+note)
	}
	for _, note := range candidate.notes {
		r.Warnings = append(r.Warnings, "candidate "+note)
	}
	r.compare(current.declarations, candidate.declarations)
	return r, nil
}

// Match exact occurrences first. A remaining pair with the same name may be
// an edited action, even when the total number of registrations did not change.
func (r *Report) compare(old, next []declaration) {
	type slot struct {
		kind        int
		name, scope string
	}
	type key struct {
		slot
		signature string
	}
	exact := make(map[key][]int)
	for i, d := range next {
		r.candidate[d.kind]++
		k := key{slot{d.kind, d.name, d.scope}, d.signature}
		exact[k] = append(exact[k], i)
	}
	used := make([]bool, len(next))
	// Original position (1-based) distinguishes unchanged multi-action
	// bindings from new or reordered registrations on the same trigger.
	order := make([]int, len(next))
	var missing []declaration
	for i, d := range old {
		r.current[d.kind]++
		k := key{slot{d.kind, d.name, d.scope}, d.signature}
		if indices := exact[k]; len(indices) > 0 {
			used[indices[0]] = true
			order[indices[0]] = i + 1
			exact[k] = indices[1:]
		} else {
			missing = append(missing, d)
		}
	}
	// Pair unmatched keys across scopes so a move shows both locations.
	byName := make(map[slot][]int)
	for i, d := range next {
		if !used[i] {
			id := slot{kind: d.kind, name: d.name}
			byName[id] = append(byName[id], i)
		}
	}
	for _, d := range missing {
		id := slot{kind: d.kind, name: d.name}
		what := fmt.Sprintf("%s %q at %s", labels[d.kind], d.name, d.location)
		if indices := byName[id]; len(indices) > 0 {
			used[indices[0]] = true
			byName[id] = indices[1:]
			r.Warnings = append(r.Warnings, "declaration changed: "+what+" -> "+next[indices[0]].location)
		} else {
			r.Warnings = append(r.Warnings, "possibly missing: "+what)
		}
	}
	seen := make(map[key]bool)
	last := make(map[slot]int)
	for i, d := range next {
		k := key{slot{d.kind, d.name, d.scope}, d.signature}
		if !used[i] && seen[k] {
			r.Warnings = append(r.Warnings, fmt.Sprintf("possible duplicate: %s %q at %s", labels[d.kind], d.name, d.location))
		} else if (d.kind == binding || d.kind == plugin) && d.name != "(dynamic)" {
			j, ok := last[k.slot]
			if ok && next[j].signature != d.signature && (order[j] == 0 || order[i] < order[j]) {
				r.Warnings = append(r.Warnings, fmt.Sprintf("possible conflict: %s %q at %s and %s", labels[d.kind], d.name, next[j].location, d.location))
			}
			last[k.slot] = i
		} else if !used[i] && r.HasCurrent && d.kind == startup {
			r.Warnings = append(r.Warnings, "additional autostart entry at "+d.location+"; check for duplicate handlers")
		}
		seen[k] = true
	}
}

// Only follow reachable regular files. In particular, a previous release or
// backup on disk is not evidence that its declarations will still be loaded.
func (inv *inventory) visit(root *os.Root, path string) error {
	path = filepath.Clean(path)
	if !filepath.IsLocal(path) || filepath.Ext(path) != ".lua" {
		return fmt.Errorf("not a local Lua file: %q", path)
	}
	full := filepath.Join(root.Name(), path)
	if inv.visited[full] {
		return nil
	}
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	data, err := root.ReadFile(path)
	if err != nil {
		return err
	}
	if inv.visited == nil {
		inv.visited = make(map[string]bool)
	}
	inv.visited[full] = true
	ts, err := tokenize(string(data))
	if err != nil {
		inv.notes = append(inv.notes, fmt.Sprintf("%s: %v", path, err))
		return nil
	}
	inv.scan(root, path, ts, true)
	return nil
}

func (inv *inventory) scan(root *os.Root, path string, ts []token, topLevel bool) {
	depth := 0
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		// Only standalone exec calls run at config load. Don't mistake a
		// command inside a callback or function for an autostart entry.
		switch t.text {
		case "function", "if", "do", "repeat":
			depth++
		case "end", "until":
			depth--
		}
		if t.body != nil {
			inv.scan(root, path, t.body, false)
		}
		if i+1 >= len(ts) || i > 0 && (ts[i-1].text == "." || ts[i-1].text == ":") {
			continue
		}
		if t.text != "require" && t.text != "dofile" && t.text != "hl" && t.text != "pcall" {
			continue
		}
		loc := fmt.Sprintf("%s:%d", path, t.line)
		switch t.text {
		case "require", "dofile":
			target := ts[i+1]
			name := target.literal()
			callerRelative := false
			if target.text == "(" {
				args := target.body
				if t.text == "dofile" && len(args) == 3 && args[1].text == ".." && signature(args[:1]) == relativeDofilePrefix {
					callerRelative = true
					args = args[2:]
				}
				name = literal(args)
			}
			if name == "" || strings.Contains(name, `\`) || filepath.IsAbs(name) {
				inv.notes = append(inv.notes, loc+": unresolved "+t.text+"; review manually")
				continue
			}
			if root == inv.output && t.text == "require" && !t.generatedRequire {
				inv.notes = append(inv.notes, loc+": apply will not rewrite this require; check the installed path")
			}
			if t.text == "dofile" {
				if !callerRelative {
					inv.notes = append(inv.notes, loc+": assuming a file-relative dofile; check the runtime path")
				}
				name = filepath.Join(filepath.Dir(path), name)
			} else if !strings.HasSuffix(name, ".lua") {
				if !strings.Contains(name, "/") {
					name = strings.ReplaceAll(name, ".", "/")
				}
				name += ".lua"
			}
			if err := inv.visit(root, name); err != nil {
				inv.notes = append(inv.notes, fmt.Sprintf("%s: unresolved %s %q: %v", loc, t.text, name, err))
			}
		case "hl":
			if i+3 >= len(ts) || ts[i+1].text != "." {
				continue
			}
			arg := ts[i+3]
			if ts[i+2].text == "define_submap" && arg.text == "(" {
				previous := inv.submap
				if len(arg.body) >= 3 && arg.body[1].text == "," && arg.body[0].literal() != "" && arg.body[2].text == "function" {
					inv.submap = arg.body[0].literal()
				} else {
					inv.notes = append(inv.notes, loc+": dynamic hl.define_submap; review bindings manually")
					inv.submap = "(dynamic)"
				}
				inv.scan(root, path, arg.body, false)
				inv.submap = previous
				i += 3
				continue
			}
			if topLevel && depth == 0 && (ts[i+2].text == "exec_cmd" || ts[i+2].text == "exec_raw") && arg.text == "(" {
				inv.declarations = append(inv.declarations, declaration{kind: startup, name: "config load", signature: signature(ts[i+2 : i+4]), location: loc})
				continue
			}
			switch arg.text {
			case "(":
				inv.call(ts[i+2].text, arg.body, loc)
			case "{":
				inv.call(ts[i+2].text, ts[i+3:i+4], loc)
			}
		case "pcall":
			args := ts[i+1].body
			if len(args) >= 5 && args[0].text == "hl" && args[1].text == "." && args[3].text == "," {
				inv.call(args[2].text, args[4:], loc)
			}
		}
	}
}

func (inv *inventory) call(fn string, args []token, loc string) {
	if len(args) == 0 {
		return
	}
	var kind int
	var scope string
	name := args[0].literal()
	switch fn {
	case "window_rule":
		kind = window
		name = ""
		if args[0].text == "{" {
			normalizeRule(args[0])
			name = "(unnamed)"
			fields(args[0], func(k string, v []token) {
				if k == "name" {
					name = literal(v)
				}
			})
		}
	case "bind":
		kind = binding
		scope = inv.submap
		if scope == "" {
			loc += " (global)"
		} else {
			loc += fmt.Sprintf(" (submap %q)", scope)
		}
		if opts := args[len(args)-1]; len(args) >= 5 && opts.text == "{" {
			for i, t := range opts.body {
				if t.text == "description" && i+1 < len(opts.body) && opts.body[i+1].text == "=" {
					opts.body[i].text = "desc"
				}
			}
			fields(opts, func(key string, v []token) {
				switch key {
				case "release", "click", "drag", "long_press":
					if name != "" && len(v) == 1 && v[0].text == "true" {
						name += " (" + key + ")"
					}
				}
			})
		}
	case "on":
		kind = callback
		if name == "hyprland.start" {
			kind = startup
		}
	case "config":
		if args[0].text != "{" {
			inv.notes = append(inv.notes, loc+": dynamic hl.config; review plugin settings")
			return
		}
		fields(args[0], func(k string, v []token) {
			if k == "plugin" || strings.HasPrefix(k, "plugin.") {
				inv.setting(k, v, loc)
			}
		})
		return
	default:
		return
	}
	if name == "" || len(args) > 1 && args[1].text != "," {
		inv.notes = append(inv.notes, loc+": dynamic hl."+fn+"; review manually")
		name = "(dynamic)"
	}
	inv.declarations = append(inv.declarations, declaration{kind: kind, name: name, signature: signature(args), location: loc, scope: scope})
}

func (inv *inventory) setting(name string, val []token, loc string) {
	if val[0].text == "{" {
		fields(val[0], func(key string, child []token) { inv.setting(name+"."+key, child, loc) })
		return
	}
	inv.declarations = append(inv.declarations, declaration{kind: plugin, name: name, signature: signature(val), location: loc})
}
