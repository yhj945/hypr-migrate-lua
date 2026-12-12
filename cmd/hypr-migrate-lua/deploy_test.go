package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestApplyAndRollbackPreserveExistingConfigTree(t *testing.T) {
	configRoot := t.TempDir()
	outputRoot := writeDeploymentTestOutput(t)
	customScript := filepath.Join(configRoot, "custom", "scripts", "keep.sh")
	oldConf := filepath.Join(configRoot, "conf.d", "rules.conf")
	writeDeploymentTestFile(t, customScript, "#!/bin/sh\n", 0o700)
	writeDeploymentTestFile(t, oldConf, "windowrule = float,class:test\n", 0o600)
	stubDeploymentCommands(t, nil)

	if err := run([]string{"apply", outputRoot, "--config-root", configRoot}); err != nil {
		t.Fatalf("run(apply) returned error: %v", err)
	}

	id := "20260819T120000Z"
	releaseRoot := filepath.Join(configRoot, "lua", id)
	rootData := readDeploymentTestFile(t, filepath.Join(configRoot, "hyprland.lua"))
	if !strings.Contains(rootData, `require("./lua/`+id+`/hyprland.lua")`) {
		t.Fatalf("root loader does not reference short release path:\n%s", rootData)
	}
	releaseData := readDeploymentTestFile(t, filepath.Join(releaseRoot, "hyprland.lua"))
	if !strings.Contains(releaseData, `require("./lua/`+id+`/conf.d/general.lua")`) {
		t.Fatalf("release require was not rewritten:\n%s", releaseData)
	}
	if _, err := os.Stat(filepath.Join(configRoot, "lua-migrated")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected lua-migrated directory: %v", err)
	}
	if got := readDeploymentTestFile(t, customScript); got != "#!/bin/sh\n" {
		t.Fatalf("custom script changed: %q", got)
	}
	if got := readDeploymentTestFile(t, oldConf); got != "windowrule = float,class:test\n" {
		t.Fatalf("old conf changed: %q", got)
	}

	if err := run([]string{"rollback", "--config-root", configRoot}); err != nil {
		t.Fatalf("run(rollback) returned error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(configRoot, "hyprland.lua")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tool-created entrypoint still exists: %v", err)
	}
	if _, err := os.Stat(releaseRoot); err != nil {
		t.Fatalf("rollback removed release: %v", err)
	}
	if _, err := os.Stat(filepath.Join(configRoot, "lua", "backups", id, "managed-entrypoint.lua")); err != nil {
		t.Fatalf("managed entrypoint backup missing: %v", err)
	}
	state, exists, err := loadDeploymentState(filepath.Join(configRoot, "lua", "state.json"))
	if err != nil || !exists || len(state.History) != 0 {
		t.Fatalf("unexpected state after rollback: exists=%v state=%+v err=%v", exists, state, err)
	}
	if got := readDeploymentTestFile(t, customScript); got != "#!/bin/sh\n" {
		t.Fatalf("custom script changed after rollback: %q", got)
	}
}

func TestRepeatedApplyAndRollbackRestoreOriginalEntrypoint(t *testing.T) {
	configRoot := t.TempDir()
	outputRoot := writeDeploymentTestOutput(t)
	original := "-- user's existing Lua entrypoint\nhl.config({})\n"
	entrypoint := filepath.Join(configRoot, "hyprland.lua")
	writeDeploymentTestFile(t, entrypoint, original, 0o640)
	stubDeploymentCommands(t, nil)

	if err := run([]string{"apply", outputRoot, "--config-root", configRoot}); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	firstLoader := readDeploymentTestFile(t, entrypoint)
	if err := run([]string{"apply", outputRoot, "--config-root", configRoot}); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	secondLoader := readDeploymentTestFile(t, entrypoint)
	if firstLoader == secondLoader {
		t.Fatal("expected a distinct second release loader")
	}

	if err := run([]string{"rollback", "--config-root", configRoot}); err != nil {
		t.Fatalf("first rollback: %v", err)
	}
	if got := readDeploymentTestFile(t, entrypoint); got != firstLoader {
		t.Fatalf("first rollback did not restore first loader:\n%s", got)
	}
	if err := run([]string{"rollback", "--config-root", configRoot}); err != nil {
		t.Fatalf("second rollback: %v", err)
	}
	if got := readDeploymentTestFile(t, entrypoint); got != original {
		t.Fatalf("second rollback did not restore original entrypoint:\n%s", got)
	}
	info, err := os.Stat(entrypoint)
	if err != nil {
		t.Fatalf("stat restored entrypoint: %v", err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("restored mode = %o, want 640", info.Mode().Perm())
	}
}

func TestApplyVerificationFailureLeavesEntrypointAndStateUnchanged(t *testing.T) {
	configRoot := t.TempDir()
	outputRoot := writeDeploymentTestOutput(t)
	entrypoint := filepath.Join(configRoot, "hyprland.lua")
	writeDeploymentTestFile(t, entrypoint, "user config\n", 0o600)
	stubDeploymentCommands(t, errors.New("verify failed"))

	err := run([]string{"apply", outputRoot, "--config-root", configRoot})
	if err == nil || !strings.Contains(err.Error(), "Hyprland rejected") {
		t.Fatalf("expected Hyprland verification error, got %v", err)
	}
	if got := readDeploymentTestFile(t, entrypoint); got != "user config\n" {
		t.Fatalf("entrypoint changed after failed verification: %q", got)
	}
	if _, err := os.Stat(filepath.Join(configRoot, "lua", "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state exists after failed verification: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(configRoot, "lua"))
	if err != nil {
		t.Fatalf("read Lua deployment directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("staged release remains after failed verification: %#v", entries)
	}
}

func TestApplyStateFailureRestoresPreviousEntrypoint(t *testing.T) {
	configRoot := t.TempDir()
	outputRoot := writeDeploymentTestOutput(t)
	entrypoint := filepath.Join(configRoot, "hyprland.lua")
	writeDeploymentTestFile(t, entrypoint, "original\n", 0o600)
	stubDeploymentCommands(t, nil)
	previousWriter := writeDeploymentStateFile
	writeDeploymentStateFile = func(string, deploymentState) error { return errors.New("state unavailable") }
	t.Cleanup(func() { writeDeploymentStateFile = previousWriter })

	err := run([]string{"apply", outputRoot, "--config-root", configRoot})
	if err == nil || !strings.Contains(err.Error(), "previous entrypoint restored") {
		t.Fatalf("expected restored-state error, got %v", err)
	}
	if got := readDeploymentTestFile(t, entrypoint); got != "original\n" {
		t.Fatalf("entrypoint was not restored: %q", got)
	}
	if _, err := os.Stat(filepath.Join(configRoot, "lua", "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state exists after write failure: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(configRoot, "lua"))
	if err != nil {
		t.Fatalf("read Lua deployment directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("staged deployment remains after state failure: %#v", entries)
	}
}

func TestRollbackRefusesModifiedManagedEntrypoint(t *testing.T) {
	configRoot := t.TempDir()
	outputRoot := writeDeploymentTestOutput(t)
	stubDeploymentCommands(t, nil)
	if err := run([]string{"apply", outputRoot, "--config-root", configRoot}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	entrypoint := filepath.Join(configRoot, "hyprland.lua")
	writeDeploymentTestFile(t, entrypoint, "user edited managed loader\n", 0o600)

	err := run([]string{"rollback", "--config-root", configRoot})
	if err == nil || !strings.Contains(err.Error(), "was modified") {
		t.Fatalf("expected modified-entrypoint refusal, got %v", err)
	}
	if got := readDeploymentTestFile(t, entrypoint); got != "user edited managed loader\n" {
		t.Fatalf("modified entrypoint was overwritten: %q", got)
	}
}

func TestRollbackRequiresPreviousManagedExtension(t *testing.T) {
	root, out := t.TempDir(), writeDeploymentTestOutput(t)
	entry := filepath.Join(root, "hyprland.lua")
	state := filepath.Join(root, "lua", "state.json")
	extension := filepath.Join(root, "custom", "hypr-migrate.lua")
	stubDeploymentCommands(t, nil)
	writeDeploymentTestFile(t, extension, "-- user extension\n", 0o600)
	if err := run([]string{"apply", out, "--config-root", root}); err != nil {
		t.Fatal(err)
	}
	first := readDeploymentTestFile(t, entry)
	if err := os.Rename(extension, extension+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"apply", out, "--config-root", root}); err != nil {
		t.Fatal(err)
	}
	active, history := readDeploymentTestFile(t, entry), readDeploymentTestFile(t, state)
	rollback := []string{"rollback", "--config-root", root}
	checkRefused := func() {
		t.Helper()
		if err := run(rollback); err == nil || !strings.Contains(err.Error(), "hypr-migrate.lua") {
			t.Fatalf("expected refusal for unavailable extension, got %v", err)
		}
		if readDeploymentTestFile(t, entry) != active || readDeploymentTestFile(t, state) != history {
			t.Fatal("failed rollback changed the entrypoint or history")
		}
	}
	checkRefused()
	if err := os.Symlink(extension+".saved", extension); err != nil {
		t.Fatal(err)
	}
	checkRefused()
	if err := os.Rename(extension+".saved", extension); err != nil {
		t.Fatal(err)
	}
	if err := run(rollback); err != nil {
		t.Fatal(err)
	}
	if readDeploymentTestFile(t, entry) != first {
		t.Fatal("retry did not restore the previous entrypoint")
	}
}

func TestRollbackRejectsCorruptState(t *testing.T) {
	configRoot := t.TempDir()
	writeDeploymentTestFile(t, filepath.Join(configRoot, "lua", "state.json"), "not json\n", 0o600)
	err := run([]string{"rollback", "--config-root", configRoot})
	if err == nil || !strings.Contains(err.Error(), "decode deployment state") {
		t.Fatalf("expected corrupt-state error, got %v", err)
	}
}

func writeDeploymentTestOutput(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeDeploymentTestFile(t, filepath.Join(root, "hyprland.lua"), `require("./conf.d/general.lua")`+"\n", 0o600)
	writeDeploymentTestFile(t, filepath.Join(root, "conf.d", "general.lua"), "hl.config({ general = { gaps_in = 4 } })\n", 0o600)
	return root
}

func writeDeploymentTestFile(t *testing.T, path string, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create parent directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readDeploymentTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func stubDeploymentCommands(t *testing.T, verifyErr error) {
	t.Helper()
	previousRunCommand := runCommand
	previousNow := deploymentNow
	deploymentNow = func() time.Time {
		return time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		switch name {
		case "luac":
			return nil, nil
		case "Hyprland":
			if len(args) != 3 || args[0] != "--config" || args[2] != "--verify-config" {
				t.Fatalf("unexpected Hyprland arguments: %#v", args)
			}
			if _, err := os.Stat(args[1]); err != nil {
				t.Fatalf("temporary verification loader missing: %v", err)
			}
			if verifyErr != nil {
				return []byte("invalid config"), verifyErr
			}
			return []byte("ok"), nil
		default:
			t.Fatalf("unexpected command: %s %#v", name, args)
			return nil, nil
		}
	}
	t.Cleanup(func() {
		runCommand = previousRunCommand
		deploymentNow = previousNow
	})
}
