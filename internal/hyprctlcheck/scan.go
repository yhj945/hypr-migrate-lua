package hyprctlcheck

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Report contains the findings and the original text needed to render a patch.
type Report struct {
	Findings []Finding
	patches  []filePatch
}

// RuntimeEvidence describes a verified session. A nil LoadedPlugins map
// means that no live plugin inventory could be established.
type RuntimeEvidence struct {
	ConfigPath    string
	LoadedPlugins map[string]bool
}

type filePatch struct {
	path  string
	lines []string
	edits []Finding
}

// CanPatch reports whether this command can be replaced without interpreting shell logic.
func (f Finding) CanPatch() bool {
	return f.replacement != ""
}

// Scan inspects Hyprland files and explicit includes under configHome without executing commands.
func Scan(configHome string, runtime RuntimeEvidence, includes ...string) (Report, error) {
	configHome, err := filepath.Abs(configHome)
	if err != nil {
		return Report{}, fmt.Errorf("resolve config home: %w", err)
	}
	info, err := os.Stat(configHome)
	if err != nil {
		return Report{}, fmt.Errorf("open config home: %w", err)
	}
	if !info.IsDir() {
		return Report{}, fmt.Errorf("config home is not a directory: %s", configHome)
	}

	roots := []string{filepath.Join(configHome, "hypr")}
	for _, include := range includes {
		root, err := includeRoot(configHome, include)
		if err != nil {
			return Report{}, err
		}
		if root != "" {
			roots = append(roots, root)
		}
	}

	var report Report
	files := make(map[string][]byte)
	for i, root := range roots {
		explicit := i > 0
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if !explicit && path == root && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if entry.IsDir() {
				if skipDirectory(entry.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			relative, err := filepath.Rel(configHome, path)
			if err != nil {
				return err
			}
			relative = filepath.ToSlash(relative)
			if _, seen := files[relative]; seen {
				return nil
			}
			scan, requireShebang := candidate(relative, explicit)
			if explicit && path == root {
				scan, requireShebang = true, false
			}
			if !scan {
				return nil
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if bytes.ContainsRune(content, 0) || (requireShebang && !bytes.HasPrefix(content, []byte("#!"))) {
				return nil
			}
			files[relative] = content

			file := filePatch{path: relative}
			for _, finding := range detect(relative, content) {
				if strings.ContainsAny(relative, "\t\r\n") {
					finding.replacement = ""
				}
				report.Findings = append(report.Findings, finding)
				if finding.CanPatch() {
					file.edits = append(file.edits, finding)
				}
			}
			if len(file.edits) > 0 {
				file.lines = strings.SplitAfter(string(content), "\n")
				if file.lines[len(file.lines)-1] == "" {
					file.lines = file.lines[:len(file.lines)-1]
				}
				report.patches = append(report.patches, file)
			}
			return nil
		})
		if err != nil {
			return Report{}, fmt.Errorf("scan %s: %w", root, err)
		}
	}
	classify(files, configHome, runtime, report.Findings)
	return report, nil
}

// includeRoot checks each component before walking an explicit include. WalkDir
// skips symlink entries but would otherwise follow a symlink in the root's parents.
func includeRoot(configHome, include string) (string, error) {
	if include == "" {
		return "", fmt.Errorf("empty include path")
	}
	root := include
	if !filepath.IsAbs(root) {
		root = filepath.Join(configHome, root)
	}
	relative, err := filepath.Rel(configHome, root)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("include path must be inside config home: %s", include)
	}
	current := configHome
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return "", fmt.Errorf("open include %s: %w", include, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || (info.IsDir() && skipDirectory(part)) {
			return "", nil
		}
	}
	return current, nil
}

func skipDirectory(name string) bool {
	switch name {
	case ".git", ".venv", "__pycache__", "node_modules", "backup", "backups", ".backup":
		return true
	default:
		return false
	}
}

func candidate(relative string, explicit bool) (scan, requireShebang bool) {
	ext := filepath.Ext(relative)
	if ext == ".conf" || ext == ".lua" {
		return true, false
	}
	if explicit {
		switch ext {
		case ".json", ".jsonc", ".json5", ".ini", ".toml", ".yaml", ".yml", ".qml", ".kdl", ".yuck":
			return true, false
		}
		if filepath.Base(relative) == "config" {
			return true, false
		}
	}
	if explicit || strings.HasPrefix(relative, "hypr/custom/scripts/") {
		switch ext {
		case ".sh", ".bash", ".zsh", ".fish", ".py", ".pl", ".rb", ".js", ".ts":
			return true, false
		case "":
			return true, true
		}
	}
	return false, false
}

// WritePatch emits a unified diff with paths relative to the scanned config home.
func (r Report) WritePatch(w io.Writer) error {
	var patch strings.Builder
	for _, file := range r.patches {
		fmt.Fprintf(&patch, "--- a/%s\t\n+++ b/%s\t\n", file.path, file.path)
		const context = 3
		for i := 0; i < len(file.edits); {
			start := max(file.edits[i].Line-context, 1)
			end := min(file.edits[i].Line+context, len(file.lines))
			next := i + 1
			for next < len(file.edits) && file.edits[next].Line-context <= end+1 {
				end = min(file.edits[next].Line+context, len(file.lines))
				next++
			}
			count := end - start + 1
			fmt.Fprintf(&patch, "@@ -%d,%d +%d,%d @@\n", start, count, start, count)
			for n := start; n <= end; n++ {
				line := file.lines[n-1]
				if i == next || n != file.edits[i].Line {
					writePatchLine(&patch, ' ', line)
					continue
				}
				updated := file.edits[i].replacement
				switch {
				case strings.HasSuffix(line, "\r\n"):
					updated += "\r\n"
				case strings.HasSuffix(line, "\n"):
					updated += "\n"
				}
				writePatchLine(&patch, '-', line)
				writePatchLine(&patch, '+', updated)
				i++
			}
		}
	}
	_, err := io.WriteString(w, patch.String())
	return err
}

func writePatchLine(w *strings.Builder, prefix byte, line string) {
	w.WriteByte(prefix)
	w.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		w.WriteString("\n\\ No newline at end of file\n")
	}
}
