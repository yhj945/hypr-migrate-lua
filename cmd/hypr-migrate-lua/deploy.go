package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yhj945/hypr-migrate-lua/internal/luacompare"
)

const deploymentStateVersion = 1
const extensionRequire = `require("./` + luacompare.Extension + `")` + "\n"

var (
	deploymentNow             = time.Now
	writeDeploymentStateFile  = defaultWriteDeploymentStateFile
	writeDeploymentEntrypoint = atomicWriteFile
)

type deploymentState struct {
	Version int                `json:"version"`
	History []deploymentRecord `json:"history"`
}

type deploymentRecord struct {
	ID             string `json:"id"`
	Release        string `json:"release"`
	Backup         string `json:"backup,omitempty"`
	HadEntrypoint  bool   `json:"had_entrypoint"`
	PreviousMode   uint32 `json:"previous_mode,omitempty"`
	PreviousSHA256 string `json:"previous_sha256,omitempty"`
	ActiveSHA256   string `json:"active_sha256"`
	AppliedAt      string `json:"applied_at"`
}

func runCompare(args []string) error {
	outputRoot, configRoot, err := parseDeploymentArgs("compare", args)
	if err != nil {
		return err
	}
	report, err := luacompare.Compare(configRoot, outputRoot)
	if err != nil {
		return err
	}
	report.Print(os.Stdout)
	return nil
}

func runApply(args []string) error {
	outputRoot, configRoot, err := parseDeploymentArgs("apply", args)
	if err != nil {
		return err
	}
	if err := ensureDeployableOutput(outputRoot); err != nil {
		return err
	}
	if _, err := validateLuaOutput(outputRoot); err != nil {
		return fmt.Errorf("validate converted output: %w", err)
	}

	luaRoot := filepath.Join(configRoot, "lua")
	statePath := filepath.Join(luaRoot, "state.json")
	state, _, err := loadDeploymentState(statePath)
	if err != nil {
		return err
	}
	entrypointPath := filepath.Join(configRoot, "hyprland.lua")
	if err := verifyActiveEntrypoint(entrypointPath, state); err != nil {
		return err
	}

	report, err := luacompare.Compare(configRoot, outputRoot)
	if err != nil {
		return err
	}
	if len(report.Warnings) > 0 {
		fmt.Fprintln(os.Stderr, "WARNING: review these differences before switching to the new configuration. Continuing non-interactive apply.")
		report.Print(os.Stderr)
	}
	if report.HasExtension {
		extension := filepath.Join(configRoot, luacompare.Extension)
		if output, err := runCommand("luac", "-p", extension); err != nil {
			return fmt.Errorf("local extension syntax: %s: %w: %s", extension, err, bytes.TrimSpace(output))
		}
		fmt.Printf("including local extension: %s\n", extension)
	}

	id, releaseDir, backupDir, err := nextDeploymentPaths(luaRoot, deploymentNow().UTC())
	if err != nil {
		return err
	}
	if pathContains(outputRoot, releaseDir) {
		return fmt.Errorf("converted output cannot contain its deployment destination: %s", releaseDir)
	}
	if err := os.MkdirAll(luaRoot, 0o700); err != nil {
		return fmt.Errorf("create Lua deployment directory: %w", err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(releaseDir)
			_ = os.RemoveAll(backupDir)
			_ = os.Remove(filepath.Join(luaRoot, "backups"))
		}
	}()
	if err := copyConfigTree(outputRoot, releaseDir); err != nil {
		return fmt.Errorf("copy converted output: %w", err)
	}
	if err := rewriteReleaseRequires(releaseDir, id); err != nil {
		return err
	}
	if _, err := validateDeployedLuaOutput(configRoot, releaseDir); err != nil {
		return err
	}

	loader := deploymentLoader(id)
	if report.HasExtension {
		loader = append(loader, extensionRequire...)
	}
	if err := verifyDeploymentLoader(configRoot, loader); err != nil {
		return err
	}

	previous, previousMode, hadEntrypoint, err := readEntrypointSnapshot(entrypointPath)
	if err != nil {
		return err
	}
	record := deploymentRecord{
		ID:            id,
		Release:       filepath.ToSlash(filepath.Join(id)),
		HadEntrypoint: hadEntrypoint,
		ActiveSHA256:  deploymentHash(loader),
		AppliedAt:     deploymentNow().UTC().Format(time.RFC3339Nano),
	}
	if hadEntrypoint {
		if err := os.MkdirAll(backupDir, 0o700); err != nil {
			return fmt.Errorf("create deployment backup: %w", err)
		}
		backupPath := filepath.Join(backupDir, "hyprland.lua")
		if err := os.WriteFile(backupPath, previous, previousMode); err != nil {
			return fmt.Errorf("back up existing hyprland.lua: %w", err)
		}
		record.Backup = filepath.ToSlash(filepath.Join("backups", id, "hyprland.lua"))
		record.PreviousMode = uint32(previousMode.Perm())
		record.PreviousSHA256 = deploymentHash(previous)
	}
	state.History = append(state.History, record)

	if err := writeDeploymentEntrypoint(entrypointPath, loader, 0o600); err != nil {
		return fmt.Errorf("activate Lua entrypoint: %w", err)
	}
	if err := writeDeploymentStateFile(statePath, state); err != nil {
		restoreErr := restoreEntrypointSnapshot(entrypointPath, previous, previousMode, hadEntrypoint)
		if restoreErr != nil {
			return fmt.Errorf("write deployment state: %w; also failed to restore previous entrypoint: %v", err, restoreErr)
		}
		return fmt.Errorf("write deployment state: %w; previous entrypoint restored", err)
	}
	cleanup = false

	fmt.Printf("applied Lua release: %s\n", releaseDir)
	if hadEntrypoint {
		fmt.Printf("backed up previous entrypoint: %s\n", filepath.Join(backupDir, "hyprland.lua"))
	} else {
		fmt.Println("previous entrypoint: none")
	}
	fmt.Printf("active entrypoint: %s\n", entrypointPath)
	fmt.Println("activation takes effect on the next Hyprland start; the current session was not reloaded")
	return nil
}

func runRollback(args []string) error {
	configRoot, err := parseRollbackArgs(args)
	if err != nil {
		return err
	}
	configRoot, err = resolveConfigRoot(configRoot)
	if err != nil {
		return err
	}
	luaRoot := filepath.Join(configRoot, "lua")
	statePath := filepath.Join(luaRoot, "state.json")
	state, exists, err := loadDeploymentState(statePath)
	if err != nil {
		return err
	}
	if !exists || len(state.History) == 0 {
		return fmt.Errorf("no applied Lua release is available to roll back")
	}
	entrypointPath := filepath.Join(configRoot, "hyprland.lua")
	if err := verifyActiveEntrypoint(entrypointPath, state); err != nil {
		return err
	}
	active, err := os.ReadFile(entrypointPath)
	if err != nil {
		return fmt.Errorf("read active entrypoint: %w", err)
	}

	record := state.History[len(state.History)-1]
	state.History = state.History[:len(state.History)-1]
	if record.HadEntrypoint {
		backupPath, err := deploymentRelativePath(luaRoot, record.Backup)
		if err != nil {
			return fmt.Errorf("invalid backup path in deployment state: %w", err)
		}
		previous, err := os.ReadFile(backupPath)
		if err != nil {
			return fmt.Errorf("read deployment backup: %w", err)
		}
		if deploymentHash(previous) != record.PreviousSHA256 {
			return fmt.Errorf("deployment backup was modified; refusing rollback: %s", backupPath)
		}
		// The first backup belongs to the user. Only managed loaders have
		// a known dependency on the separately maintained extension.
		if len(state.History) > 0 && bytes.Contains(previous, []byte(extensionRequire)) {
			present, err := luacompare.ExtensionExists(configRoot)
			if err != nil {
				return fmt.Errorf("cannot roll back to a loader requiring %s: %w", luacompare.Extension, err)
			}
			if !present {
				return fmt.Errorf("previous loader requires %s; restore the file before retrying rollback", luacompare.Extension)
			}
		}
		mode := os.FileMode(record.PreviousMode)
		if mode == 0 {
			mode = 0o600
		}
		if err := writeDeploymentEntrypoint(entrypointPath, previous, mode); err != nil {
			return fmt.Errorf("restore previous entrypoint: %w", err)
		}
		if err := writeDeploymentStateFile(statePath, state); err != nil {
			restoreErr := writeDeploymentEntrypoint(entrypointPath, active, 0o600)
			if restoreErr != nil {
				return fmt.Errorf("write rollback state: %w; also failed to reactivate current entrypoint: %v", err, restoreErr)
			}
			return fmt.Errorf("write rollback state: %w; current entrypoint reactivated", err)
		}
		fmt.Printf("restored previous entrypoint: %s\n", entrypointPath)
	} else {
		retiredPath := filepath.Join(luaRoot, "backups", record.ID, "managed-entrypoint.lua")
		if err := os.MkdirAll(filepath.Dir(retiredPath), 0o700); err != nil {
			return fmt.Errorf("create rollback backup directory: %w", err)
		}
		if _, err := os.Lstat(retiredPath); err == nil {
			return fmt.Errorf("rollback backup already exists: %s", retiredPath)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat rollback backup: %w", err)
		}
		if err := os.Rename(entrypointPath, retiredPath); err != nil {
			return fmt.Errorf("retire managed entrypoint: %w", err)
		}
		if err := writeDeploymentStateFile(statePath, state); err != nil {
			restoreErr := os.Rename(retiredPath, entrypointPath)
			if restoreErr != nil {
				return fmt.Errorf("write rollback state: %w; also failed to restore active entrypoint: %v", err, restoreErr)
			}
			return fmt.Errorf("write rollback state: %w; current entrypoint restored", err)
		}
		fmt.Printf("removed tool-created entrypoint: %s\n", entrypointPath)
	}
	fmt.Printf("rolled back release: %s\n", record.ID)
	fmt.Println("rollback takes effect on the next Hyprland start; the current session was not reloaded")
	return nil
}

func parseDeploymentArgs(command string, args []string) (string, string, error) {
	var outputRoot string
	configRoot := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--config-root":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				return "", "", fmt.Errorf("%s requires --config-root value", command)
			}
			if configRoot != "" {
				return "", "", fmt.Errorf("%s accepts --config-root only once", command)
			}
			configRoot = args[i+1]
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return "", "", fmt.Errorf("%s unknown argument %q", command, args[i])
			}
			if outputRoot != "" {
				return "", "", fmt.Errorf("%s accepts one converted output directory", command)
			}
			outputRoot = args[i]
		}
	}
	if outputRoot == "" {
		return "", "", fmt.Errorf("%s requires <out-dir>", command)
	}
	if configRoot == "" {
		var err error
		configRoot, err = defaultHyprConfigRoot()
		if err != nil {
			return "", "", err
		}
	}
	configRoot, err := resolveConfigRoot(configRoot)
	if err != nil {
		return "", "", err
	}
	outputRoot, err = filepath.Abs(outputRoot)
	if err != nil {
		return "", "", fmt.Errorf("resolve converted output: %w", err)
	}
	return outputRoot, configRoot, nil
}

func parseRollbackArgs(args []string) (string, error) {
	configRoot := ""
	for i := 0; i < len(args); i++ {
		if args[i] != "--config-root" {
			return "", fmt.Errorf("rollback unknown argument %q", args[i])
		}
		if i+1 >= len(args) {
			return "", fmt.Errorf("rollback requires --config-root value")
		}
		if configRoot != "" {
			return "", fmt.Errorf("rollback accepts --config-root only once")
		}
		configRoot = args[i+1]
		i++
	}
	if configRoot == "" {
		var err error
		configRoot, err = defaultHyprConfigRoot()
		if err != nil {
			return "", err
		}
	}
	return configRoot, nil
}

func defaultHyprConfigRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "hypr"), nil
}

func resolveConfigRoot(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve Hyprland config directory: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", fmt.Errorf("stat Hyprland config directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("Hyprland config root is not a directory: %s", absolute)
	}
	return absolute, nil
}

func ensureDeployableOutput(root string) error {
	entrypoint := filepath.Join(root, "hyprland.lua")
	info, err := os.Stat(entrypoint)
	if err != nil {
		return fmt.Errorf("converted output requires hyprland.lua: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("converted output hyprland.lua must be a regular file")
	}
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk converted output: %w", walkErr)
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat converted output entry: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("converted output contains unsupported symlink: %s", path)
		}
		if !entry.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("converted output contains unsupported entry: %s", path)
		}
		return nil
	})
}

func nextDeploymentPaths(luaRoot string, now time.Time) (string, string, string, error) {
	base := now.Format("20060102T150405Z")
	for attempt := 1; attempt <= 1000; attempt++ {
		id := base
		if attempt > 1 {
			id = fmt.Sprintf("%s-%d", base, attempt)
		}
		releaseDir := filepath.Join(luaRoot, id)
		backupDir := filepath.Join(luaRoot, "backups", id)
		_, releaseErr := os.Lstat(releaseDir)
		_, backupErr := os.Lstat(backupDir)
		if errors.Is(releaseErr, os.ErrNotExist) && errors.Is(backupErr, os.ErrNotExist) {
			return id, releaseDir, backupDir, nil
		}
		if releaseErr != nil && !errors.Is(releaseErr, os.ErrNotExist) {
			return "", "", "", fmt.Errorf("stat release path: %w", releaseErr)
		}
		if backupErr != nil && !errors.Is(backupErr, os.ErrNotExist) {
			return "", "", "", fmt.Errorf("stat backup path: %w", backupErr)
		}
	}
	return "", "", "", fmt.Errorf("could not allocate a unique Lua release ID")
}

func rewriteReleaseRequires(releaseRoot string, id string) error {
	prefix := "./" + filepath.ToSlash(filepath.Join("lua", id)) + "/"
	return filepath.WalkDir(releaseRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk copied Lua release: %w", walkErr)
		}
		if entry.IsDir() || filepath.Ext(path) != ".lua" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read copied Lua file: %w", err)
		}
		rewritten := requirePattern.ReplaceAllFunc(data, func(match []byte) []byte {
			parts := requirePattern.FindSubmatch(match)
			if len(parts) != 2 || !bytes.HasPrefix(parts[1], []byte("./")) {
				return match
			}
			return []byte(`require("` + prefix + strings.TrimPrefix(string(parts[1]), "./") + `")`)
		})
		if bytes.Equal(data, rewritten) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat copied Lua file: %w", err)
		}
		if err := os.WriteFile(path, rewritten, info.Mode().Perm()); err != nil {
			return fmt.Errorf("rewrite copied Lua requires: %w", err)
		}
		return nil
	})
}

func validateDeployedLuaOutput(configRoot string, releaseRoot string) (int, error) {
	count := 0
	err := filepath.WalkDir(releaseRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk deployed Lua release: %w", walkErr)
		}
		if entry.IsDir() || filepath.Ext(path) != ".lua" {
			return nil
		}
		count++
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read deployed Lua: %w", err)
		}
		if output, err := runCommand("luac", "-p", path); err != nil {
			return fmt.Errorf("deployed Lua syntax: %s: %w: %s", path, err, bytes.TrimSpace(output))
		}
		return validateLuaReferences(configRoot, path, data)
	})
	if err != nil {
		return count, fmt.Errorf("validate deployed Lua release: %w", err)
	}
	return count, nil
}

func deploymentLoader(id string) []byte {
	return []byte(fmt.Sprintf("-- Managed by hypr-migrate-lua.\n-- Active release: %s\n-- Run `hypr-migrate-lua rollback` to restore the previous entrypoint.\nrequire(\"./lua/%s/hyprland.lua\")\n", id, id))
}

func verifyDeploymentLoader(configRoot string, loader []byte) error {
	file, err := os.CreateTemp(configRoot, ".hypr-migrate-verify-*.lua")
	if err != nil {
		return fmt.Errorf("create temporary Hyprland verifier: %w", err)
	}
	path := file.Name()
	defer os.Remove(path)
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return fmt.Errorf("set temporary Hyprland verifier mode: %w", err)
	}
	if _, err := file.Write(loader); err != nil {
		_ = file.Close()
		return fmt.Errorf("write temporary Hyprland verifier: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary Hyprland verifier: %w", err)
	}
	if output, err := runCommand("Hyprland", "--config", path, "--verify-config"); err != nil {
		return fmt.Errorf("Hyprland rejected deployed Lua config: %w: %s", err, bytes.TrimSpace(output))
	}
	return nil
}

func readEntrypointSnapshot(path string) ([]byte, os.FileMode, bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, fmt.Errorf("stat existing hyprland.lua: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, 0, false, fmt.Errorf("existing hyprland.lua is not a regular file; refusing to replace it")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, false, fmt.Errorf("read existing hyprland.lua: %w", err)
	}
	return data, info.Mode().Perm(), true, nil
}

func restoreEntrypointSnapshot(path string, data []byte, mode os.FileMode, existed bool) error {
	if existed {
		return atomicWriteFile(path, data, mode)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func verifyActiveEntrypoint(path string, state deploymentState) error {
	if len(state.History) == 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read managed hyprland.lua: %w", err)
	}
	want := state.History[len(state.History)-1].ActiveSHA256
	if deploymentHash(data) != want {
		return fmt.Errorf("managed hyprland.lua was modified; refusing to overwrite it: %s", path)
	}
	return nil
}

func loadDeploymentState(path string) (deploymentState, bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return deploymentState{Version: deploymentStateVersion}, false, nil
	}
	if err != nil {
		return deploymentState{}, false, fmt.Errorf("open deployment state: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var state deploymentState
	if err := decoder.Decode(&state); err != nil {
		return deploymentState{}, true, fmt.Errorf("decode deployment state: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return deploymentState{}, true, fmt.Errorf("decode deployment state: trailing JSON value")
		}
		return deploymentState{}, true, fmt.Errorf("decode deployment state: %w", err)
	}
	if state.Version != deploymentStateVersion {
		return deploymentState{}, true, fmt.Errorf("unsupported deployment state version: %d", state.Version)
	}
	for i, record := range state.History {
		if record.ID == "" || record.Release == "" || record.ActiveSHA256 == "" {
			return deploymentState{}, true, fmt.Errorf("invalid deployment state record %d", i)
		}
		if record.HadEntrypoint && (record.Backup == "" || record.PreviousSHA256 == "") {
			return deploymentState{}, true, fmt.Errorf("invalid deployment backup record %d", i)
		}
	}
	return state, true, nil
}

func defaultWriteDeploymentStateFile(path string, state deploymentState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode deployment state: %w", err)
	}
	data = append(data, '\n')
	return atomicWriteFile(path, data, 0o600)
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".hypr-migrate-write-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	cleanup := true
	defer func() {
		_ = file.Close()
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	if err := file.Chmod(mode.Perm()); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func deploymentRelativePath(root string, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) {
		return "", fmt.Errorf("path must be relative")
	}
	resolved := filepath.Join(root, filepath.FromSlash(relative))
	if !pathContains(root, resolved) {
		return "", fmt.Errorf("path escapes deployment directory")
	}
	return resolved, nil
}

func pathContains(parent string, child string) bool {
	relative, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func deploymentHash(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}
