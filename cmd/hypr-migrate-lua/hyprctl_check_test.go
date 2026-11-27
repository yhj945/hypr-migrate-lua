package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckHyprctlReportAndPatchStreams(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	path := filepath.Join(root, "hypr", "hypridle.conf")
	const source = "listener {\n    timeout = 300\n    on-timeout = hyprctl dispatch dpms off\n}\n"
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := runCheckHyprctl(nil, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	report := stdout.String()
	if !strings.Contains(report, path+":3: [patch available] [current config]") || stderr.Len() != 0 {
		t.Fatalf("expected file and line on stdout, got stdout %q, stderr %q", report, stderr.String())
	}

	stdout.Reset()
	if err := runCheckHyprctl([]string{"--config-home", root, "--patch"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if patch := stdout.String(); !strings.HasPrefix(patch, "--- a/hypr/hypridle.conf") || !strings.Contains(patch, "\n-    on-timeout = hyprctl dispatch dpms off\n") || strings.Contains(patch, "patch available") {
		t.Fatalf("expected patch only on stdout, got %q", patch)
	}
	if stderr.String() != report {
		t.Fatalf("expected unchanged report on stderr, got %q", stderr.String())
	}
}

func TestCheckHyprctlReportShowsUsageAndEvidence(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"hypr/hyprland.lua":           "hl.exec_cmd('hyprctl dispatch workspace 3')\n",
		"hypr/hyprland.conf":          "exec-once = hyprctl dispatch dpms off\n",
		"hypr/custom/scripts/zoom.sh": "hyprctl keyword cursor:zoom_factor 2\n",
		"hypr/custom/scripts/test.py": "sample = ['hyprctl', 'dispatch', 'workspace', '3']\n",
	}
	for path, content := range files {
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	if err := runCheckHyprctl([]string{"--config-home", root}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"hypr/hyprland.lua:1: [manual review] [current config]",
		"hypr/hyprland.conf:1: [patch available] [old config]",
		"hypr/custom/scripts/zoom.sh:1: [manual review] [usage unknown]",
		"hypr/custom/scripts/test.py:1: [test example]",
		"No current configuration reference",
		"usage: current config=1, unknown=1, inactive plugin=0, old config=1, test example=1",
	} {
		if !strings.Contains(stdout.String(), fragment) {
			t.Errorf("report missing %q:\n%s", fragment, stdout.String())
		}
	}
}

func TestCheckHyprctlScansExtraPathsOnlyOnRequest(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"panel/Main.qml": "Item {\n  // hyprctl dispatch workspace 1\n  property string command: \"hyprctl dispatch workspace 2\"\n}\n",
		"hotkeys":        "hyprctl dispatch workspace 3\n",
	}
	for name, source := range files {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	args := []string{"--config-home", root}
	if err := runCheckHyprctl(args, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "legacy hyprctl findings: 0") {
		t.Fatalf("extra paths should not be checked by default:\n%s", stdout.String())
	}
	stdout.Reset()
	args = append(args, "--include", "panel", "--include", filepath.Join(root, "hotkeys"))
	if err := runCheckHyprctl(args, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"panel/Main.qml:3: [manual review] [usage unknown]", "hotkeys:1: [manual review] [usage unknown]", "legacy hyprctl findings: 2"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("report missing %q:\n%s", want, stdout.String())
		}
	}
}
