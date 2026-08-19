package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var (
	startNestedHyprland   = defaultStartNestedHyprland
	nestedStartupTimeout  = 10 * time.Second
	nestedShutdownTimeout = 5 * time.Second
	nestedPollInterval    = 100 * time.Millisecond
)

var hyprlandStartPattern = regexp.MustCompile(`hl\.on\s*\(\s*["']hyprland\.start["']`)

type nestedProcess interface {
	PID() int
	Wait() error
	Signal(os.Signal) error
}

type execNestedProcess struct {
	command *exec.Cmd
}

func (process *execNestedProcess) PID() int {
	return process.command.Process.Pid
}

func (process *execNestedProcess) Wait() error {
	return process.command.Wait()
}

func (process *execNestedProcess) Signal(signal os.Signal) error {
	return process.command.Process.Signal(signal)
}

func defaultStartNestedHyprland(configPath string, logPath string) (nestedProcess, error) {
	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create nested Hyprland log: %w", err)
	}
	command := exec.Command("Hyprland", "--config", configPath)
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf("start nested Hyprland: %w", err)
	}
	if err := logFile.Close(); err != nil {
		_ = command.Process.Signal(syscall.SIGTERM)
		return nil, fmt.Errorf("close nested Hyprland log: %w", err)
	}
	return &execNestedProcess{command: command}, nil
}

func runNestedRuntimeCheck(configPath string) error {
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	return runNestedRuntimeCheckContext(ctx, configPath)
}

func runNestedRuntimeCheckContext(ctx context.Context, configPath string) error {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return fmt.Errorf("runtime-check --launch-nested requires WAYLAND_DISPLAY; run it from a Wayland session")
	}
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		return fmt.Errorf("runtime-check --launch-nested requires XDG_RUNTIME_DIR")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("nested runtime-check canceled before launch: %w", err)
	}

	tempRoot, safeConfigPath, disabledModules, err := createSafeNestedConfig(configPath)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempRoot)

	logPath := filepath.Join(tempRoot, "hyprland.log")
	process, err := startNestedHyprland(safeConfigPath, logPath)
	if err != nil {
		return withNestedLog(err, logPath)
	}
	done := make(chan error, 1)
	go func() {
		done <- process.Wait()
	}()

	fmt.Printf("nested safe config: %s\n", safeConfigPath)
	fmt.Printf("autostart modules disabled: %d\n", disabledModules)
	fmt.Printf("nested Hyprland pid: %d\n", process.PID())

	instance, processExited, err := waitForNestedInstance(ctx, process.PID(), done)
	if err != nil {
		if !processExited {
			cleanupErr := terminateNestedProcess(process, done)
			if cleanupErr != nil {
				err = errors.Join(err, cleanupErr)
			}
		}
		return withNestedLog(err, logPath)
	}
	fmt.Printf("nested Hyprland instance: %s\n", instance)

	checkErr := checkRuntimeInstance(instance)
	cleanupErr := stopNestedInstance(instance, process, done)
	if ctx.Err() != nil {
		checkErr = errors.Join(checkErr, fmt.Errorf("nested runtime-check interrupted: %w", ctx.Err()))
	}
	if cleanupErr != nil {
		checkErr = errors.Join(checkErr, cleanupErr)
	}
	if checkErr != nil {
		return withNestedLog(checkErr, logPath)
	}
	fmt.Println("nested Hyprland exited")
	return nil
}

type hyprlandInstance struct {
	Instance string `json:"instance"`
	PID      int    `json:"pid"`
}

func waitForNestedInstance(ctx context.Context, pid int, done <-chan error) (string, bool, error) {
	timer := time.NewTimer(nestedStartupTimeout)
	defer timer.Stop()
	ticker := time.NewTicker(nestedPollInterval)
	defer ticker.Stop()
	var lastQueryErr error

	for {
		select {
		case waitErr := <-done:
			if waitErr == nil {
				return "", true, fmt.Errorf("nested Hyprland exited before registering an instance")
			}
			return "", true, fmt.Errorf("nested Hyprland exited before registering an instance: %w", waitErr)
		default:
		}

		instance, queryErr := nestedInstanceForPID(pid)
		if queryErr == nil && instance != "" {
			return instance, false, nil
		}
		if queryErr != nil {
			lastQueryErr = queryErr
		}

		select {
		case <-ctx.Done():
			return "", false, fmt.Errorf("nested Hyprland startup canceled: %w", ctx.Err())
		case waitErr := <-done:
			if waitErr == nil {
				return "", true, fmt.Errorf("nested Hyprland exited before registering an instance")
			}
			return "", true, fmt.Errorf("nested Hyprland exited before registering an instance: %w", waitErr)
		case <-timer.C:
			if lastQueryErr != nil {
				return "", false, fmt.Errorf("timed out waiting for nested Hyprland instance: %w", lastQueryErr)
			}
			return "", false, fmt.Errorf("timed out waiting for nested Hyprland instance for pid %d", pid)
		case <-ticker.C:
		}
	}
}

func nestedInstanceForPID(pid int) (string, error) {
	output, err := runCommand("hyprctl", "-j", "instances")
	if err != nil {
		return "", fmt.Errorf("query Hyprland instances: %w: %s", err, strings.TrimSpace(string(output)))
	}
	var instances []hyprlandInstance
	if err := json.Unmarshal(output, &instances); err != nil {
		return "", fmt.Errorf("decode Hyprland instances: %w", err)
	}
	for _, instance := range instances {
		if instance.PID == pid {
			return instance.Instance, nil
		}
	}
	return "", nil
}

func stopNestedInstance(instance string, process nestedProcess, done <-chan error) error {
	output, exitErr := runCommand("hyprctl", "--instance", instance, "dispatch", "hl.dsp.exit()")
	if exitErr == nil {
		select {
		case <-done:
			return nil
		case <-time.After(nestedShutdownTimeout):
		}
	}

	terminateErr := terminateNestedProcess(process, done)
	if exitErr != nil {
		exitErr = fmt.Errorf("exit nested Hyprland instance %s: %w: %s", instance, exitErr, strings.TrimSpace(string(output)))
	}
	return errors.Join(exitErr, terminateErr)
}

func terminateNestedProcess(process nestedProcess, done <-chan error) error {
	select {
	case <-done:
		return nil
	default:
	}
	if err := process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("terminate nested Hyprland pid %d: %w", process.PID(), err)
	}
	select {
	case <-done:
		return nil
	case <-time.After(nestedShutdownTimeout):
	}
	if err := process.Signal(syscall.SIGKILL); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill unresponsive nested Hyprland pid %d: %w", process.PID(), err)
	}
	select {
	case <-done:
		return nil
	case <-time.After(nestedShutdownTimeout):
		return fmt.Errorf("nested Hyprland pid %d did not exit", process.PID())
	}
}

func createSafeNestedConfig(configPath string) (string, string, int, error) {
	absoluteConfig, err := filepath.Abs(configPath)
	if err != nil {
		return "", "", 0, fmt.Errorf("resolve nested config: %w", err)
	}
	info, err := os.Stat(absoluteConfig)
	if err != nil {
		return "", "", 0, fmt.Errorf("stat nested config: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", "", 0, fmt.Errorf("runtime-check --config requires a regular Lua file")
	}
	if filepath.Ext(absoluteConfig) != ".lua" {
		return "", "", 0, fmt.Errorf("runtime-check --config requires a .lua file")
	}

	tempRoot, err := os.MkdirTemp("", "hypr-migrate-runtime-")
	if err != nil {
		return "", "", 0, fmt.Errorf("create nested test directory: %w", err)
	}
	configRoot := filepath.Join(tempRoot, "config")
	if err := copyConfigTree(filepath.Dir(absoluteConfig), configRoot); err != nil {
		_ = os.RemoveAll(tempRoot)
		return "", "", 0, err
	}
	safeConfigPath := filepath.Join(configRoot, filepath.Base(absoluteConfig))
	disabledModules, err := disableNestedAutostart(safeConfigPath)
	if err != nil {
		_ = os.RemoveAll(tempRoot)
		return "", "", 0, err
	}
	if err := rejectUnknownNestedAutostart(configRoot); err != nil {
		_ = os.RemoveAll(tempRoot)
		return "", "", 0, err
	}
	return tempRoot, safeConfigPath, disabledModules, nil
}

func copyConfigTree(sourceRoot string, destinationRoot string) error {
	return filepath.WalkDir(sourceRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk nested config: %w", walkErr)
		}
		relative, err := filepath.Rel(sourceRoot, path)
		if err != nil {
			return fmt.Errorf("resolve nested config path: %w", err)
		}
		destination := filepath.Join(destinationRoot, relative)
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat nested config entry: %w", err)
		}
		if entry.IsDir() {
			if err := os.MkdirAll(destination, info.Mode().Perm()); err != nil {
				return fmt.Errorf("create nested config directory: %w", err)
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("read nested config symlink: %w", err)
			}
			if err := os.Symlink(target, destination); err != nil {
				return fmt.Errorf("copy nested config symlink: %w", err)
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported nested config entry: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read nested config entry: %w", err)
		}
		if err := os.WriteFile(destination, data, info.Mode().Perm()); err != nil {
			return fmt.Errorf("copy nested config entry: %w", err)
		}
		return nil
	})
}

func disableNestedAutostart(configPath string) (int, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return 0, fmt.Errorf("read nested main config: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	disabled := 0
	for index, line := range lines {
		code := strings.TrimSpace(stripLuaComment(line))
		if !isGeneratedAutostartRequire(code) {
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		lines[index] = indent + "-- nested-safe: disabled " + strings.TrimSpace(line)
		disabled++
	}
	header := "-- Generated nested-safe copy; the source configuration was not modified.\n"
	if err := os.WriteFile(configPath, []byte(header+strings.Join(lines, "\n")), 0o600); err != nil {
		return 0, fmt.Errorf("write nested-safe main config: %w", err)
	}
	return disabled, nil
}

func rejectUnknownNestedAutostart(configRoot string) error {
	return filepath.WalkDir(configRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".lua" {
			return nil
		}
		relative, err := filepath.Rel(configRoot, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == "conf.d/execs.lua" || relative == "custom/execs.lua" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read nested-safe config: %w", err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			code := strings.TrimSpace(stripLuaComment(line))
			if isGeneratedAutostartRequire(code) || hyprlandStartPattern.MatchString(code) {
				return fmt.Errorf("safe nested launch refused: unrecognized autostart in %s", relative)
			}
		}
		return nil
	})
}

func stripLuaComment(line string) string {
	if index := strings.Index(line, "--"); index >= 0 {
		return line[:index]
	}
	return line
}

func isGeneratedAutostartRequire(code string) bool {
	switch code {
	case `require("./conf.d/execs.lua")`, `require('./conf.d/execs.lua')`,
		`require("./conf.d/execs")`, `require('./conf.d/execs')`,
		`require("./custom/execs.lua")`, `require('./custom/execs.lua')`,
		`require("./custom/execs")`, `require('./custom/execs')`:
		return true
	default:
		return false
	}
}

func withNestedLog(baseErr error, logPath string) error {
	data, err := os.ReadFile(logPath)
	if err != nil || len(strings.TrimSpace(string(data))) == 0 {
		return baseErr
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	const maxLines = 40
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return fmt.Errorf("%w\nnested Hyprland log tail:\n%s", baseErr, strings.Join(lines, "\n"))
}
