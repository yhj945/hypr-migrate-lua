package hyprctlcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanFindsCommandsAndOnlyPatchesSafeLines(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"hypr/hypridle.conf":          "listener {\n    timeout = 1200\n    on-timeout = hyprctl dispatch dpms off # screen off\n    on-resume = hyprctl dispatch dpms on\n}\n",
		"hypr/conf.d/execs.conf":      "exec-once = hyprctl dispatch workspace 3\n",
		"hypr/custom/scripts/launch":  "#!/bin/sh\nhyprctl dispatch \"$action\" \"$target\"\n",
		"hypr/custom/scripts/zoom.sh": "hyprctl keyword cursor:zoom_factor \"$scale\"\n",
		"hypr/backups/old.conf":       "exec = hyprctl dispatch dpms off\n",
	}
	for path, content := range files {
		writeFixture(t, root, path, content)
	}
	if err := os.Symlink(filepath.Join(root, "hypr", "backups", "old.conf"), filepath.Join(root, "hypr", "symlink.conf")); err != nil {
		t.Fatal(err)
	}

	report, err := Scan(root, RuntimeEvidence{})
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{
		{Path: "hypr/conf.d/execs.conf", Line: 1},
		{Path: "hypr/custom/scripts/launch", Line: 2},
		{Path: "hypr/custom/scripts/zoom.sh", Line: 1},
		{Path: "hypr/hypridle.conf", Line: 3, replacement: "expected"},
		{Path: "hypr/hypridle.conf", Line: 4, replacement: "expected"},
	}
	if len(report.Findings) != len(want) {
		t.Fatalf("findings: got %+v, want %d", report.Findings, len(want))
	}
	for i, finding := range report.Findings {
		if finding.Path != want[i].Path || finding.Line != want[i].Line ||
			finding.Suggestion == "" || finding.CanPatch() != want[i].CanPatch() {
			t.Errorf("finding %d: got %+v, want path %s, line %d, can patch %v",
				i, finding, want[i].Path, want[i].Line, want[i].CanPatch())
		}
	}

	var patch bytes.Buffer
	if err := report.WritePatch(&patch); err != nil {
		t.Fatal(err)
	}
	diff := patch.String()
	for _, want := range []string{
		"--- a/hypr/hypridle.conf\t\n", "+++ b/hypr/hypridle.conf\t\n",
		"@@ -1,5 +1,5 @@\n",
		"+    on-timeout = hyprctl dispatch 'hl.dsp.dpms({ action = \"disable\" })' # screen off\n",
		"+    on-resume = hyprctl dispatch 'hl.dsp.dpms({ action = \"enable\" })'\n",
	} {
		if !strings.Contains(diff, want) {
			t.Errorf("patch missing %q:\n%s", want, diff)
		}
	}
	if strings.Count(diff, "\n+++ ") != 1 || strings.Count(diff, "\n@@ ") != 1 {
		t.Fatalf("expected only one patch hunk for the adjacent changes:\n%s", diff)
	}
	for path, want := range files {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || string(got) != want {
			t.Errorf("input %s changed: %v", path, err)
		}
	}
}

func TestScanOptInAdditionalConfigsOnly(t *testing.T) {
	root := t.TempDir()
	for name, source := range map[string]string{
		"hypr/hypridle.conf":  "on-timeout = hyprctl dispatch dpms off\n",
		"waybar/config":       "{ \"on-click\": \"hyprctl dispatch workspace 2\" }\n",
		"panel/App.qml":       "command: \"hyprctl dispatch workspace 3\"\n",
		"panel/rules.conf":    "exec = hyprctl dispatch dpms on\n",
		"panel/commands":      "hyprctl dispatch workspace 4\n",
		"panel/data.bin":      "\x00hyprctl dispatch dpms off",
		"panel/backup/a.conf": "exec = hyprctl dispatch dpms off\n",
	} {
		writeFixture(t, root, name, source)
	}

	report, err := Scan(root, RuntimeEvidence{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 1 || report.Findings[0].Path != "hypr/hypridle.conf" {
		t.Fatalf("default scan must only include Hyprland: %+v", report.Findings)
	}

	report, err = Scan(root, RuntimeEvidence{}, "panel", filepath.Join(root, "panel", "App.qml"),
		"panel/commands", "panel/data.bin", "hypr", "waybar")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"hypr/hypridle.conf", "panel/App.qml", "panel/rules.conf", "panel/commands", "waybar/config"}
	if len(report.Findings) != len(want) {
		t.Fatalf("findings = %+v, want %v", report.Findings, want)
	}
	for i, finding := range report.Findings {
		if finding.Path != want[i] || finding.CanPatch() != (i == 0) || (i > 0 && finding.Usage != UsageUnknown) {
			t.Errorf("unexpected finding for %s: %+v", want[i], finding)
		}
	}
}

func TestScanConfinesAdditionalConfigsToConfigHome(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFixture(t, outside, "external.conf", "exec = hyprctl dispatch dpms off\n")
	if err := os.Symlink(outside, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, include := range []string{"", ".", "../", "missing", filepath.Join(outside, "external.conf")} {
		if _, err := Scan(root, RuntimeEvidence{}, include); err == nil {
			t.Errorf("Scan unexpectedly accepted include %q", include)
		}
	}
	report, err := Scan(root, RuntimeEvidence{}, "alias", "alias/external.conf")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 {
		t.Fatalf("unexpected findings through a symlink: %+v", report.Findings)
	}
}

func TestWritePatchPreservesOriginalLineEndings(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "hypr/conf.d/window rules.conf", "exec = hyprctl dispatch dpms off\r\n# intervening comment\r\nexec = hyprctl dispatch dpms on")

	report, err := Scan(root, RuntimeEvidence{})
	if err != nil {
		t.Fatal(err)
	}
	var patch bytes.Buffer
	if err := report.WritePatch(&patch); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"+++ b/hypr/conf.d/window rules.conf\t\n",
		"+exec = hyprctl dispatch 'hl.dsp.dpms({ action = \"disable\" })'\r\n",
		"+exec = hyprctl dispatch 'hl.dsp.dpms({ action = \"enable\" })'\n\\ No newline at end of file\n",
	} {
		if !strings.Contains(patch.String(), want) {
			t.Errorf("patch missing %q:\n%s", want, patch.String())
		}
	}
}

func writeFixture(t *testing.T, root, path, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
