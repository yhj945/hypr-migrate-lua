package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	previousVersion := version
	version = "v9.9.9-test"
	t.Cleanup(func() {
		version = previousVersion
	})

	stdout := captureStdout(t, func() {
		if err := run([]string{"--version"}); err != nil {
			t.Fatalf("run(--version) returned error: %v", err)
		}
	})
	if stdout != "v9.9.9-test\n" {
		t.Fatalf("unexpected version output: %q", stdout)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	if err := run([]string{"unknown"}); err == nil {
		t.Fatal("run(unknown) returned nil error")
	}
}

func TestRunHelp(t *testing.T) {
	if err := run([]string{"help"}); err != nil {
		t.Fatalf("run(help) returned error: %v", err)
	}
}

func TestRunNoArgs(t *testing.T) {
	if err := run(nil); err != nil {
		t.Fatalf("run(nil) returned error: %v", err)
	}
}

func TestRunInvalidFlag(t *testing.T) {
	if err := run([]string{"--missing"}); err == nil {
		t.Fatal("run(--missing) returned nil error")
	}
}

func TestRunConvertWritesLuaOutput(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "general.conf")
	output := filepath.Join(tmp, "general.lua")
	source := "general {\n    gaps_in = 4\n}\n"
	want := "hl.config({\n    general = {\n        gaps_in = 4,\n    },\n})\n"

	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	if err := run([]string{"convert", input, "--out", output}); err != nil {
		t.Fatalf("run(convert) returned error: %v", err)
	}

	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(data) != want {
		t.Fatalf("unexpected output:\nwant:\n%s\ngot:\n%s", want, data)
	}
}

func TestRunConvertCreatesOutputParentDirectory(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "general.conf")
	output := filepath.Join(tmp, "out", "nested", "general.lua")
	if err := os.WriteFile(input, []byte("general {\n    gaps_in = 4\n}\n"), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	if err := run([]string{"convert", input, "--out", output}); err != nil {
		t.Fatalf("run(convert) returned error: %v", err)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("expected output file: %v", err)
	}
}

func TestRunConvertRequiresOut(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "general.conf")
	if err := os.WriteFile(input, []byte("general {\n    gaps_in = 4\n}\n"), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	err := run([]string{"convert", input})
	if err == nil {
		t.Fatal("run(convert without --out) returned nil error")
	}
	if !strings.Contains(err.Error(), "--out") {
		t.Fatalf("expected --out error, got %v", err)
	}
}

func TestRunConvertPrintsReport(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "hyprland.conf")
	output := filepath.Join(tmp, "hyprland.lua")
	source := "general {\n    gaps_in = 4\n}\nmonitor = ,preferred,auto,1\n"
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"convert", input, "--out", output}); err != nil {
			t.Fatalf("run(convert) returned error: %v", err)
		}
	})

	want := "converted config items: 3\nreview warnings: 0\n"
	if stdout != want {
		t.Fatalf("unexpected report output:\nwant:\n%s\ngot:\n%s", want, stdout)
	}
}

func TestRunAnalyzeDirPrintsReportWithoutWritingLua(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "hypr")
	if err := os.MkdirAll(filepath.Join(root, "conf.d"), 0o700); err != nil {
		t.Fatalf("create source tree: %v", err)
	}
	files := map[string]string{
		"hyprland.conf":       "general {\n    gaps_in = 4\n}\n",
		"conf.d/monitor.conf": "monitor = ,preferred,auto,1\n",
		"notes.txt":           "ignored\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"analyze", root}); err != nil {
			t.Fatalf("run(analyze) returned error: %v", err)
		}
	})

	wantReport := "converted config items: 3\nreview warnings: 0\n"
	if stdout != wantReport {
		t.Fatalf("unexpected report output:\nwant:\n%s\ngot:\n%s", wantReport, stdout)
	}
	for _, name := range []string{"hyprland.lua", filepath.Join("conf.d", "monitor.lua"), "notes.lua"} {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected generated file %s or stat failed: %v", name, err)
		}
	}
}

func TestRunConvertDirWritesLuaFilesAndPrintsReport(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "hypr")
	outRoot := filepath.Join(tmp, "out")
	if err := os.MkdirAll(filepath.Join(root, "conf.d"), 0o700); err != nil {
		t.Fatalf("create source tree: %v", err)
	}
	files := map[string]string{
		"hyprland.conf":       "general {\n    gaps_in = 4\n}\n",
		"conf.d/monitor.conf": "monitor = ,preferred,auto,1\n",
		"notes.txt":           "ignored\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"convert-dir", root, "--out", outRoot}); err != nil {
			t.Fatalf("run(convert-dir) returned error: %v", err)
		}
	})

	wantOutputs := map[string]string{
		"hyprland.lua":       "hl.config({\n    general = {\n        gaps_in = 4,\n    },\n})\n",
		"conf.d/monitor.lua": "hl.monitor({ output = \"\", mode = \"preferred\", position = \"auto\", scale = 1 })\n",
	}
	for name, want := range wantOutputs {
		path := filepath.Join(outRoot, filepath.FromSlash(name))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if string(data) != want {
			t.Fatalf("unexpected %s output:\nwant:\n%s\ngot:\n%s", name, want, data)
		}
	}
	if _, err := os.Stat(filepath.Join(outRoot, "notes.lua")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("non-conf file produced output or stat failed: %v", err)
	}

	wantReport := "converted config items: 3\nreview warnings: 0\n"
	if stdout != wantReport {
		t.Fatalf("unexpected report output:\nwant:\n%s\ngot:\n%s", wantReport, stdout)
	}
}

func TestMigrationReportsOnlyConversionWithLegacyHyprctl(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "no-session"))
	root := filepath.Join(tmp, "hypr")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	const legacyCommand = "hyprctl dispatch workspace 2"
	if err := os.WriteFile(filepath.Join(root, "hyprland.conf"), []byte("exec-once = "+legacyCommand+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	outRoot := filepath.Join(tmp, "out")
	for _, args := range [][]string{{"analyze", root}, {"convert-dir", root, "--out", outRoot}} {
		t.Run(args[0], func(t *testing.T) {
			stdout := captureStdout(t, func() {
				if err := run(args); err != nil {
					t.Fatal(err)
				}
			})
			if want := "converted config items: 1\nreview warnings: 0\n"; stdout != want {
				t.Fatalf("expected conversion report only: want %q, got %q", want, stdout)
			}
		})
	}
	data, err := os.ReadFile(filepath.Join(outRoot, "hyprland.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), legacyCommand) {
		t.Fatalf("expected the command to be preserved in converted Lua, got:\n%s", data)
	}
}

func TestRunAnalyzeSkipsNonHyprlandConfigTrees(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "hypr")
	for _, dir := range []string{"conf.d", "hypr", "backup", "backups", ".backup"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	files := map[string]string{
		"conf.d/general.conf": "general {\n    gaps_in = 4\n}\n",
		"hyprlock.conf":       "monitor =\n",
		"hyprpaper.conf":      "preload = ~/wallpaper.png\n",
		"hypridle.conf":       "listener {\n    timeout = 300\n}\n",
		"hypr/nested.conf":    "monitor =\n",
		"backup/old.conf":     "monitor =\n",
		"backups/old.conf":    "monitor =\n",
		".backup/old.conf":    "monitor =\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"analyze", root}); err != nil {
			t.Fatalf("run(analyze) returned error: %v", err)
		}
	})

	wantReport := "converted config items: 2\nreview warnings: 0\n"
	if stdout != wantReport {
		t.Fatalf("unexpected report output:\nwant:\n%s\ngot:\n%s", wantReport, stdout)
	}
}

func TestRunConvertDirSkipsNonHyprlandConfigTrees(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "hypr")
	outRoot := filepath.Join(tmp, "out")
	for _, dir := range []string{"conf.d", "hypr", "backup"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	files := map[string]string{
		"conf.d/general.conf": "general {\n    gaps_in = 4\n}\n",
		"hyprlock.conf":       "monitor =\n",
		"hyprpaper.conf":      "preload = ~/wallpaper.png\n",
		"hypridle.conf":       "listener {\n    timeout = 300\n}\n",
		"hypr/nested.conf":    "monitor =\n",
		"backup/old.conf":     "monitor =\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	if err := run([]string{"convert-dir", root, "--out", outRoot}); err != nil {
		t.Fatalf("run(convert-dir) returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(outRoot, "conf.d", "general.lua")); err != nil {
		t.Fatalf("expected converted general.lua: %v", err)
	}
	for _, name := range []string{"hyprlock.lua", "hyprpaper.lua", "hypridle.lua", filepath.Join("hypr", "nested.lua"), filepath.Join("backup", "old.lua")} {
		if _, err := os.Stat(filepath.Join(outRoot, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected skipped output %s or stat failed: %v", name, err)
		}
	}
}

func TestRunConvertDirRejectsFileInput(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "hyprland.conf")
	outRoot := filepath.Join(tmp, "out")
	if err := os.WriteFile(input, []byte("general {\n    gaps_in = 4\n}\n"), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	err := run([]string{"convert-dir", input, "--out", outRoot})
	if err == nil {
		t.Fatal("run(convert-dir with file input) returned nil error")
	}
	if !strings.Contains(err.Error(), "input directory") {
		t.Fatalf("expected input directory error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outRoot, ".lua")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected .lua output or stat failed: %v", err)
	}
}

func TestRunConvertDirRequiresOutValue(t *testing.T) {
	err := run([]string{"convert-dir", "some-dir", "--out"})
	if err == nil {
		t.Fatal("run(convert-dir without --out value) returned nil error")
	}
	if !strings.Contains(err.Error(), "convert-dir requires --out value") {
		t.Fatalf("expected convert-dir --out value error, got %v", err)
	}
}

func TestRunValidateChecksLuaSyntaxAndRequireReferences(t *testing.T) {
	stubSuccessfulCommands(t)
	tmp := t.TempDir()
	root := filepath.Join(tmp, "out")
	if err := os.MkdirAll(filepath.Join(root, "conf.d"), 0o700); err != nil {
		t.Fatalf("create output tree: %v", err)
	}
	files := map[string]string{
		"hyprland.lua":       "require(\"./conf.d/general.lua\")\n",
		"conf.d/general.lua": "hl.config({ general = { gaps_in = 4 } })\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"validate", root}); err != nil {
			t.Fatalf("run(validate) returned error: %v", err)
		}
	})

	if stdout != "validated Lua files: 2\n" {
		t.Fatalf("unexpected validate output: %q", stdout)
	}
}

func TestRunValidateFailsWhenRequireTargetMissing(t *testing.T) {
	stubSuccessfulCommands(t)
	tmp := t.TempDir()
	root := filepath.Join(tmp, "out")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("create output tree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "hyprland.lua"), []byte("require(\"./conf.d/missing.lua\")\n"), 0o600); err != nil {
		t.Fatalf("write hyprland.lua: %v", err)
	}

	err := run([]string{"validate", root})
	if err == nil {
		t.Fatal("run(validate with missing require target) returned nil error")
	}
	if !strings.Contains(err.Error(), "./conf.d/missing.lua") {
		t.Fatalf("expected missing require target error, got %v", err)
	}
}

func TestRunValidateChecksNestedRelativeDofileReferences(t *testing.T) {
	stubSuccessfulCommands(t)
	tmp := t.TempDir()
	root := filepath.Join(tmp, "out")
	if err := os.MkdirAll(filepath.Join(root, "conf.d"), 0o700); err != nil {
		t.Fatalf("create conf.d: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "themes"), 0o700); err != nil {
		t.Fatalf("create themes: %v", err)
	}
	files := map[string]string{
		"hyprland.lua":      "dofile(\"conf.d/colors.lua\")\n",
		"conf.d/colors.lua": "dofile((debug.getinfo(1, \"S\").source:match(\"^@(.*/)\") or \"\") .. \"../themes/mocha.lua\")\n",
		"themes/mocha.lua":  "hl.config({})\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"validate", root}); err != nil {
			t.Fatalf("run(validate) returned error: %v", err)
		}
	})

	if stdout != "validated Lua files: 3\n" {
		t.Fatalf("unexpected validate output: %q", stdout)
	}
}

func TestRunValidateFailsWhenDofileTargetMissing(t *testing.T) {
	stubSuccessfulCommands(t)
	tmp := t.TempDir()
	root := filepath.Join(tmp, "out")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("create output tree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "hyprland.lua"), []byte("dofile(\"missing.lua\")\n"), 0o600); err != nil {
		t.Fatalf("write hyprland.lua: %v", err)
	}

	err := run([]string{"validate", root})
	if err == nil {
		t.Fatal("run(validate with missing dofile target) returned nil error")
	}
	if !strings.Contains(err.Error(), "missing.lua") {
		t.Fatalf("expected missing dofile target error, got %v", err)
	}
}

func TestRunValidateFailsWhenRuntimeSafeDofileTargetMissing(t *testing.T) {
	stubSuccessfulCommands(t)
	tmp := t.TempDir()
	root := filepath.Join(tmp, "out")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("create output tree: %v", err)
	}
	source := "dofile((debug.getinfo(1, \"S\").source:match(\"^@(.*/)\") or \"\") .. \"missing.lua\")\n"
	if err := os.WriteFile(filepath.Join(root, "hyprland.lua"), []byte(source), 0o600); err != nil {
		t.Fatalf("write hyprland.lua: %v", err)
	}

	err := run([]string{"validate", root})
	if err == nil {
		t.Fatal("run(validate with missing runtime-safe dofile target) returned nil error")
	}
	if !strings.Contains(err.Error(), "missing.lua") {
		t.Fatalf("expected missing dofile target error, got %v", err)
	}
}

func TestRunValidateWithHyprlandVerifyConfig(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "out")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("create output tree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "hyprland.lua"), []byte("hl.config({})\n"), 0o600); err != nil {
		t.Fatalf("write hyprland.lua: %v", err)
	}

	var gotName string
	var gotArgs []string
	runCommand = func(name string, args ...string) ([]byte, error) {
		gotName = name
		gotArgs = append([]string{}, args...)
		return []byte("ok"), nil
	}
	defer func() { runCommand = defaultRunCommand }()

	if err := run([]string{"validate", root, "--hyprland"}); err != nil {
		t.Fatalf("run(validate --hyprland) returned error: %v", err)
	}

	wantConfig := filepath.Join(root, "hyprland.lua")
	if gotName != "Hyprland" {
		t.Fatalf("expected Hyprland command, got %q", gotName)
	}
	wantArgs := []string{"--config", wantConfig, "--verify-config"}
	if strings.Join(gotArgs, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("unexpected Hyprland args:\nwant: %#v\ngot:  %#v", wantArgs, gotArgs)
	}
}

func TestRunRuntimeCheckReportsInstanceState(t *testing.T) {
	responses := map[string][]byte{
		"--instance nested configerrors": {},
		"--instance nested -j binds":     []byte(`[{"modmask":64},{"modmask":8}]`),
		"--instance nested plugin list":  []byte("no plugins loaded\n"),
		"--instance nested -j clients":   []byte(`[{"class":"kitty"}]`),
		"--instance nested rollinglog":   []byte("line one\nline two\n"),
	}
	var calls []string
	previous := runCommand
	runCommand = func(name string, args ...string) ([]byte, error) {
		if name != "hyprctl" {
			t.Fatalf("expected hyprctl command, got %q", name)
		}
		key := strings.Join(args, " ")
		calls = append(calls, key)
		output, ok := responses[key]
		if !ok {
			t.Fatalf("unexpected hyprctl arguments: %q", key)
		}
		return output, nil
	}
	t.Cleanup(func() { runCommand = previous })

	stdout := captureStdout(t, func() {
		if err := run([]string{"runtime-check", "--instance", "nested"}); err != nil {
			t.Fatalf("run(runtime-check) returned error: %v", err)
		}
	})

	wants := []string{
		"runtime check instance: nested",
		"[ok] configuration errors: none reported",
		"[ok] registered binds: 2",
		"[ok] loaded plugins: no plugins loaded",
		"[ok] windows: 1",
		"[ok] rolling log: last 2 line(s)\nline one\nline two",
		"runtime checks: 5 succeeded, 0 failed",
		"manual verification still required",
	}
	for _, want := range wants {
		if !strings.Contains(stdout, want) {
			t.Fatalf("runtime-check output missing %q:\n%s", want, stdout)
		}
	}
	if len(calls) != 5 {
		t.Fatalf("expected five hyprctl calls, got %d: %#v", len(calls), calls)
	}
}

func TestRunRuntimeCheckContinuesAfterQueryFailure(t *testing.T) {
	callCount := 0
	previous := runCommand
	runCommand = func(_ string, args ...string) ([]byte, error) {
		callCount++
		key := strings.Join(args, " ")
		if key == "--instance 1 -j binds" {
			return []byte("no such instance"), errors.New("exit status 1")
		}
		if key == "--instance 1 -j clients" {
			return []byte("[]"), nil
		}
		return nil, nil
	}
	t.Cleanup(func() { runCommand = previous })

	var runErr error
	stdout := captureStdout(t, func() {
		runErr = run([]string{"runtime-check", "-i", "1"})
	})

	if runErr == nil {
		t.Fatal("run(runtime-check with failed query) returned nil error")
	}
	if !strings.Contains(runErr.Error(), "1 of 5 checks failed") {
		t.Fatalf("unexpected runtime-check error: %v", runErr)
	}
	if !strings.Contains(stdout, "[error] registered binds: exit status 1: no such instance") {
		t.Fatalf("missing failed query report:\n%s", stdout)
	}
	if !strings.Contains(stdout, "runtime checks: 4 succeeded, 1 failed") {
		t.Fatalf("missing runtime-check summary:\n%s", stdout)
	}
	if callCount != 5 {
		t.Fatalf("expected remaining checks after failure, got %d calls", callCount)
	}
}

func TestRunRuntimeCheckRejectsInvalidJSONResponse(t *testing.T) {
	previous := runCommand
	runCommand = func(_ string, args ...string) ([]byte, error) {
		if strings.Join(args, " ") == "--instance nested -j binds" {
			return []byte("not-json"), nil
		}
		if strings.Join(args, " ") == "--instance nested -j clients" {
			return []byte("[]"), nil
		}
		return nil, nil
	}
	t.Cleanup(func() { runCommand = previous })

	var runErr error
	stdout := captureStdout(t, func() {
		runErr = run([]string{"runtime-check", "--instance", "nested"})
	})

	if runErr == nil {
		t.Fatal("run(runtime-check with invalid JSON) returned nil error")
	}
	if !strings.Contains(stdout, "[error] registered binds: invalid JSON response") {
		t.Fatalf("missing invalid JSON report:\n%s", stdout)
	}
}

func TestRunRuntimeCheckRequiresInstance(t *testing.T) {
	err := run([]string{"runtime-check"})
	if err == nil {
		t.Fatal("run(runtime-check without instance) returned nil error")
	}
	if !strings.Contains(err.Error(), "--instance <signature-or-index>") {
		t.Fatalf("unexpected missing instance error: %v", err)
	}
}

func TestRunConvertRefusesExistingOutput(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "general.conf")
	output := filepath.Join(tmp, "general.lua")
	original := "existing output"
	if err := os.WriteFile(input, []byte("general {\n    gaps_in = 4\n}\n"), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if err := os.WriteFile(output, []byte(original), 0o600); err != nil {
		t.Fatalf("write output: %v", err)
	}

	err := run([]string{"convert", input, "--out", output})
	if err == nil {
		t.Fatal("run(convert with existing output) returned nil error")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected already exists error, got %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(data) != original {
		t.Fatalf("existing output was overwritten: %q", data)
	}
}

func TestWriteCreatedOutputReturnsCloseError(t *testing.T) {
	file := failingOutputFile{closeErr: errors.New("close failed")}

	err := writeCreatedOutput("out.lua", file, "lua")
	if err == nil {
		t.Fatal("writeCreatedOutput returned nil error")
	}
	if !strings.Contains(err.Error(), "close failed") {
		t.Fatalf("expected close error, got %v", err)
	}
}

func TestWriteCreatedOutputRemovesPartialFileOnWriteError(t *testing.T) {
	tmp := t.TempDir()
	output := filepath.Join(tmp, "general.lua")
	if err := os.WriteFile(output, []byte("partial"), 0o600); err != nil {
		t.Fatalf("write partial output: %v", err)
	}
	file := failingOutputFile{writeErr: errors.New("write failed")}

	err := writeCreatedOutput(output, file, "lua")
	if err == nil {
		t.Fatal("writeCreatedOutput returned nil error")
	}
	if !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("expected write error, got %v", err)
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial output still exists or stat failed: %v", err)
	}
}

type failingOutputFile struct {
	writeErr error
	closeErr error
}

func (f failingOutputFile) WriteString(string) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return 0, nil
}

func (f failingOutputFile) Close() error {
	return f.closeErr
}

func stubSuccessfulCommands(t *testing.T) {
	t.Helper()
	previous := runCommand
	runCommand = func(string, ...string) ([]byte, error) {
		return nil, nil
	}
	t.Cleanup(func() { runCommand = previous })
}

func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	oldStdout := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}
	os.Stdout = write
	defer func() {
		os.Stdout = oldStdout
	}()

	run()
	if err := write.Close(); err != nil {
		t.Fatalf("close stdout pipe: %v", err)
	}
	data, err := io.ReadAll(read)
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}
	return string(data)
}

func TestAnalyzeRequiresInputDirectory(t *testing.T) {
	err := run([]string{"analyze"})
	if err == nil {
		t.Fatal("run(analyze without input) returned nil error")
	}
	if !strings.Contains(err.Error(), "input directory") {
		t.Fatalf("expected input directory error, got %v", err)
	}
}
