package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareFollowsEntrypointsWithoutExecutingLua(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeDeploymentTestFile(t, filepath.Join(root, "hyprland.lua"), `require("./lua/v1/hyprland.lua")`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(root, "lua/v1/hyprland.lua"), `require("./lua/v1/rules.lua")
require("./lua/v1/rules.lua")
--[=[ hl.bind("ignore", f) ]=]
local text = [[hl.window_rule({name="ignore"})]]
error("must never run")
`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(root, "lua/v1/rules.lua"), `hl.window_rule {
    name = "my-rule", match = { class="test" }
}
local press = hl.bind("mouse:272", hide)
local release = hl.bind("mouse:272", show, {release=true})
hl.on("window.open", first)
hl.on("window.open", second)
pcall(hl.config, {plugin = {demo = { enabled = true }}})
`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(root, "lua/old/hyprland.lua"), `hl.bind("ignore", f)`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(out, "hyprland.lua"), `hl.window_rule({name='different'})
hl.bind('mouse:272',show,{release=true})
hl.on("window.open",second)
hl.on("window.close",other)
hl.on("hyprland.start",function() hl.exec_cmd("private-command") end)
require(dynamicPath)
`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(out, "unused.lua"), `hl.bind("ignore", f)`, 0o600)
	got := captureStdout(t, func() {
		if err := run([]string{"compare", out, "--config-root", root}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"Window rules: 1 -> 1", "Keybindings: 2 -> 1", "Event callbacks: 2 -> 2", "Autostart entries: 0 -> 1",
		"my-rule", "mouse:272", "window.open", "plugin.demo.enabled", "lua/v1/rules.lua:4", "lua/v1/rules.lua:6", "unresolved require", "hyprland.lua:5"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"ignore", "private-command", "lua/v1/rules.lua:5", "lua/v1/rules.lua:7"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "lua", "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected state: %v", err)
	}
}

func TestCompareIncludesExtensionAndDetectsChangedActions(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeDeploymentTestFile(t, filepath.Join(root, "hyprland.lua"), `hl.window_rule({name="dialog", match={modal=true},max_size={640,480}})
hl.bind("SUPER + A", action1)
hl.on("window.active", myHandler)
`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(root, "custom/hypr-migrate.lua"), `hl.on('window.active',myHandler)`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(out, "hyprland.lua"), `hl.window_rule({name="dialog", match={modal="1",},max_size="640 480",})
hl.bind("SUPER + A", action2)
`, 0o600)
	got := captureStdout(t, func() {
		if err := run([]string{"compare", "--config-root", root, out}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(got, "Event callbacks: 1 -> 1") || !strings.Contains(got, "SUPER + A") || !strings.Contains(got, "changed") ||
		strings.Contains(got, "dialog") || strings.Contains(got, "window.active") {
		t.Fatalf("unexpected comparison:\n%s", got)
	}
}

func TestCompareDetectsConflictingExtensionRegistrations(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	base := `hl.config({plugin={demo={enabled=true}}})
hl.bind("SUPER + A", first)
hl.bind("mouse:272", press)
hl.define_submap("resize", function() hl.bind("h", left) end)
hl.bind("ALT + Tab", cycle)
hl.bind("ALT + Tab", raise)
`
	for _, dir := range []string{root, out} {
		writeDeploymentTestFile(t, filepath.Join(dir, "hyprland.lua"), base, 0o600)
	}
	writeDeploymentTestFile(t, filepath.Join(root, "custom/hypr-migrate.lua"), `hl.config({["plugin.demo.enabled"]=false})
hl.bind("SUPER + A", second)
hl.bind("mouse:272", release, {release=true})
hl.bind("h", globalAction)
`, 0o600)
	got := captureStdout(t, func() {
		if err := run([]string{"compare", out, "--config-root", root}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"plugin.demo.enabled", "SUPER + A", "hyprland.lua:1", "hyprland.lua:2", "custom/hypr-migrate.lua:1", "custom/hypr-migrate.lua:2"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Count(got, "[review]") != 2 || strings.Contains(got, "mouse:272") || strings.Contains(got, "ALT + Tab") {
		t.Fatalf("unexpected conflicts:\n%s", got)
	}
}

func TestCompareDetectsBindingMovedOutOfSubmap(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeDeploymentTestFile(t, filepath.Join(root, "hyprland.lua"), `hl.define_submap("resize", function()
    hl.bind("h", left)
end)
hl.bind("k", up)`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(out, "hyprland.lua"), `hl.bind("h", left)
hl.bind("k", up)`, 0o600)
	got := captureStdout(t, func() {
		if err := run([]string{"compare", out, "--config-root", root}); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Count(got, "[review]") != 1 || !strings.Contains(got, "resize") || !strings.Contains(got, "global") || !strings.Contains(got, "hyprland.lua:2") {
		t.Fatalf("expected only the moved binding:\n%s", got)
	}
}

func TestCompareFirstInstallChecksImportsAndDuplicateRegistrations(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeDeploymentTestFile(t, filepath.Join(root, "custom/hypr-migrate.lua"), `hl.bind("SUPER + A", action, {description="test"})`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(out, "hyprland.lua"), `require('./keys.lua')
require("./external.lua")
hl.exec_cmd("at startup")
local function later() hl.exec_cmd("not at startup") end
`, 0o600)
	writeDeploymentTestFile(t, filepath.Join(out, "keys.lua"), `hl.bind("SUPER + A", action, {desc="test"})`, 0o600)
	if err := os.Symlink(filepath.Join(root, "custom/hypr-migrate.lua"), filepath.Join(out, "external.lua")); err != nil {
		t.Fatal(err)
	}
	got := captureStdout(t, func() {
		if err := run([]string{"compare", out, "--config-root", root}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"first installation", "will not rewrite", "unresolved require", "Keybindings: 0 -> 2", "possible duplicate", "custom/hypr-migrate.lua:1", "Autostart entries: 0 -> 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestApplyDoesNotLoadExtensionThroughLinkedDirectory(t *testing.T) {
	root, other, out := t.TempDir(), t.TempDir(), writeDeploymentTestOutput(t)
	writeDeploymentTestFile(t, filepath.Join(other, "hypr-migrate.lua"), `error("unrelated file")`, 0o600)
	if err := os.Symlink(other, filepath.Join(root, "custom")); err != nil {
		t.Fatal(err)
	}
	stubDeploymentCommands(t, nil)
	if err := run([]string{"apply", out, "--config-root", root}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readDeploymentTestFile(t, filepath.Join(root, "hyprland.lua")), "hypr-migrate.lua") {
		t.Fatal("unexpected extension from linked directory")
	}
}

func TestApplyLoadsPersistentExtensionAfterRelease(t *testing.T) {
	root, out := t.TempDir(), writeDeploymentTestOutput(t)
	entry := filepath.Join(root, "hyprland.lua")
	extension := filepath.Join(root, "custom/hypr-migrate.lua")
	writeDeploymentTestFile(t, extension, `hl.on("window.open", custom)`, 0o600)
	stubDeploymentCommands(t, nil)
	if err := run([]string{"apply", out, "--config-root", root}); err != nil {
		t.Fatal(err)
	}
	first := readDeploymentTestFile(t, entry)
	if !strings.HasSuffix(first, `require("./lua/20260819T120000Z/hyprland.lua")
require("./custom/hypr-migrate.lua")
`) {
		t.Fatalf("unexpected loader:\n%s", first)
	}
	changed := `hl.on("window.close", custom)`
	writeDeploymentTestFile(t, extension, changed, 0o600)
	if err := run([]string{"apply", out, "--config-root", root}); err != nil {
		t.Fatal(err)
	}
	if got := readDeploymentTestFile(t, entry); got == first || strings.Count(got, "custom/hypr-migrate.lua") != 1 {
		t.Fatalf("unexpected second loader: %s", got)
	}
	if err := run([]string{"rollback", "--config-root", root}); err != nil {
		t.Fatal(err)
	}
	if readDeploymentTestFile(t, entry) != first || readDeploymentTestFile(t, extension) != changed {
		t.Fatal("rollback did not preserve the extension and restore the first loader")
	}
}

func TestApplyRejectsInvalidExtensionBeforeDeployment(t *testing.T) {
	root, out := t.TempDir(), writeDeploymentTestOutput(t)
	extension := filepath.Join(root, "custom/hypr-migrate.lua")
	writeDeploymentTestFile(t, extension, "broken(", 0o600)
	stubDeploymentCommands(t, nil)
	original := runCommand
	runCommand = func(name string, args ...string) ([]byte, error) {
		if name == "luac" && args[1] == extension {
			return nil, errors.New("bad extension")
		}
		return original(name, args...)
	}
	err := run([]string{"apply", out, "--config-root", root})
	if err == nil || !strings.Contains(err.Error(), "bad extension") {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, name := range []string{"hyprland.lua", "lua"} {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected deployment artifact %s: %v", name, err)
		}
	}
}
