package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fakeNestedProcess struct {
	pid     int
	done    chan error
	signals []os.Signal
}

func newFakeNestedProcess(pid int) *fakeNestedProcess {
	return &fakeNestedProcess{pid: pid, done: make(chan error, 1)}
}

func (process *fakeNestedProcess) PID() int {
	return process.pid
}

func (process *fakeNestedProcess) Wait() error {
	return <-process.done
}

func (process *fakeNestedProcess) Signal(signal os.Signal) error {
	process.signals = append(process.signals, signal)
	process.finish(fmt.Errorf("received %v", signal))
	return nil
}

func (process *fakeNestedProcess) finish(err error) {
	select {
	case process.done <- err:
	default:
	}
}

func TestRunNestedRuntimeCheckStartsChecksAndStopsSafeInstance(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	configPath, originalSource := writeNestedTestConfig(t, "")
	process := newFakeNestedProcess(4242)
	var launchedConfig string
	var tempRoot string
	var exitCall string

	stubNestedProcessHooks(t)
	startNestedHyprland = func(configPath string, logPath string) (nestedProcess, error) {
		launchedConfig = configPath
		tempRoot = filepath.Dir(filepath.Dir(configPath))
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("read nested-safe config: %v", err)
		}
		source := string(data)
		if strings.Contains(source, `require("./conf.d/execs.lua")`) && !strings.Contains(source, `-- nested-safe: disabled require("./conf.d/execs.lua")`) {
			t.Fatalf("conf.d autostart was not disabled:\n%s", source)
		}
		if strings.Contains(source, `require("./custom/execs.lua")`) && !strings.Contains(source, `-- nested-safe: disabled require("./custom/execs.lua")`) {
			t.Fatalf("custom autostart was not disabled:\n%s", source)
		}
		if err := os.WriteFile(logPath, []byte("nested test log\n"), 0o600); err != nil {
			t.Fatalf("write nested log: %v", err)
		}
		return process, nil
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		if name != "hyprctl" {
			t.Fatalf("expected hyprctl, got %q", name)
		}
		key := strings.Join(args, " ")
		switch key {
		case "-j instances":
			return []byte(`[{"instance":"nested-signature","pid":4242}]`), nil
		case "--instance nested-signature configerrors":
			return nil, nil
		case "--instance nested-signature -j binds":
			return []byte(`[{},{}]`), nil
		case "--instance nested-signature plugin list":
			return []byte("no plugins loaded\n"), nil
		case "--instance nested-signature -j clients":
			return []byte(`[]`), nil
		case "--instance nested-signature rollinglog":
			return []byte("ready\n"), nil
		case "--instance nested-signature dispatch hl.dsp.exit()":
			exitCall = key
			process.finish(nil)
			return nil, nil
		default:
			t.Fatalf("unexpected hyprctl call: %s", key)
			return nil, nil
		}
	}

	stdout := captureStdout(t, func() {
		if err := run([]string{"runtime-check", "--config", configPath, "--launch-nested"}); err != nil {
			t.Fatalf("run nested runtime-check: %v", err)
		}
	})

	for _, want := range []string{
		"autostart modules disabled: 2",
		"nested Hyprland pid: 4242",
		"nested Hyprland instance: nested-signature",
		"runtime checks: 5 succeeded, 0 failed",
		"nested Hyprland exited",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("nested runtime output missing %q:\n%s", want, stdout)
		}
	}
	if launchedConfig == configPath {
		t.Fatal("nested Hyprland used the original config instead of a safe copy")
	}
	if exitCall != "--instance nested-signature dispatch hl.dsp.exit()" {
		t.Fatalf("nested instance was not exited explicitly: %q", exitCall)
	}
	if len(process.signals) != 0 {
		t.Fatalf("normal shutdown unexpectedly signaled process: %#v", process.signals)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read original config: %v", err)
	}
	if string(data) != originalSource {
		t.Fatalf("original config was modified:\n%s", data)
	}
	if _, err := os.Stat(tempRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary nested directory was not removed: %v", err)
	}
}

func TestRunNestedRuntimeCheckTimesOutAndTerminatesChild(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	configPath, _ := writeNestedTestConfig(t, "")
	process := newFakeNestedProcess(5252)
	var tempRoot string

	stubNestedProcessHooks(t)
	nestedStartupTimeout = 5 * time.Millisecond
	nestedPollInterval = time.Millisecond
	nestedShutdownTimeout = 20 * time.Millisecond
	startNestedHyprland = func(configPath string, _ string) (nestedProcess, error) {
		tempRoot = filepath.Dir(filepath.Dir(configPath))
		return process, nil
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		if name == "hyprctl" && strings.Join(args, " ") == "-j instances" {
			return []byte(`[]`), nil
		}
		t.Fatalf("unexpected command: %s %s", name, strings.Join(args, " "))
		return nil, nil
	}

	err := runNestedRuntimeCheckContext(context.Background(), configPath)
	if err == nil || !strings.Contains(err.Error(), "timed out waiting") {
		t.Fatalf("expected nested startup timeout, got %v", err)
	}
	if len(process.signals) != 1 || process.signals[0] != syscall.SIGTERM {
		t.Fatalf("expected targeted SIGTERM, got %#v", process.signals)
	}
	if _, statErr := os.Stat(tempRoot); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("temporary nested directory was not removed: %v", statErr)
	}
}

func TestRunNestedRuntimeCheckReportsEarlyProcessExit(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	configPath, _ := writeNestedTestConfig(t, "")
	process := newFakeNestedProcess(6262)
	process.finish(errors.New("startup failed"))

	stubNestedProcessHooks(t)
	startNestedHyprland = func(string, string) (nestedProcess, error) {
		return process, nil
	}
	runCommand = func(string, ...string) ([]byte, error) {
		return []byte(`[]`), nil
	}

	err := runNestedRuntimeCheckContext(context.Background(), configPath)
	if err == nil || !strings.Contains(err.Error(), "exited before registering") || !strings.Contains(err.Error(), "startup failed") {
		t.Fatalf("expected early exit error, got %v", err)
	}
	if len(process.signals) != 0 {
		t.Fatalf("already-exited process was signaled: %#v", process.signals)
	}
}

func TestRunNestedRuntimeCheckCancellationTerminatesChild(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	configPath, _ := writeNestedTestConfig(t, "")
	process := newFakeNestedProcess(7272)
	ctx, cancel := context.WithCancel(context.Background())

	stubNestedProcessHooks(t)
	nestedShutdownTimeout = 20 * time.Millisecond
	startNestedHyprland = func(string, string) (nestedProcess, error) {
		return process, nil
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		if name == "hyprctl" && strings.Join(args, " ") == "-j instances" {
			cancel()
			return []byte(`[]`), nil
		}
		t.Fatalf("unexpected command: %s %s", name, strings.Join(args, " "))
		return nil, nil
	}

	err := runNestedRuntimeCheckContext(ctx, configPath)
	if err == nil || !strings.Contains(err.Error(), "startup canceled") {
		t.Fatalf("expected canceled startup, got %v", err)
	}
	if len(process.signals) != 1 || process.signals[0] != syscall.SIGTERM {
		t.Fatalf("expected targeted SIGTERM after cancellation, got %#v", process.signals)
	}
}

func TestCreateSafeNestedConfigRejectsUnknownAutostart(t *testing.T) {
	configPath, _ := writeNestedTestConfig(t, `hl.on("hyprland.start", function()\n    hl.exec_cmd("unexpected")\nend)\n`)

	tempRoot, _, _, err := createSafeNestedConfig(configPath)
	if tempRoot != "" {
		t.Fatalf("unexpected retained temp directory: %s", tempRoot)
	}
	if err == nil || !strings.Contains(err.Error(), "unrecognized autostart in custom/general.lua") {
		t.Fatalf("expected unknown autostart rejection, got %v", err)
	}
}

func TestRunNestedRuntimeCheckRequiresWaylandEnvironment(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	err := runNestedRuntimeCheckContext(context.Background(), "/tmp/hyprland.lua")
	if err == nil || !strings.Contains(err.Error(), "requires WAYLAND_DISPLAY") {
		t.Fatalf("expected WAYLAND_DISPLAY error, got %v", err)
	}
}

func TestParseRuntimeCheckNestedArguments(t *testing.T) {
	options, err := parseRuntimeCheckArgs([]string{"--config", "/tmp/hyprland.lua", "--launch-nested"})
	if err != nil {
		t.Fatalf("parse nested runtime arguments: %v", err)
	}
	if !options.launchNested || options.configPath != "/tmp/hyprland.lua" || options.instance != "" {
		t.Fatalf("unexpected nested runtime options: %+v", options)
	}

	if _, err := parseRuntimeCheckArgs([]string{"--instance", "0", "--config", "/tmp/hyprland.lua", "--launch-nested"}); err == nil {
		t.Fatal("expected mutually exclusive runtime options error")
	}
	if _, err := parseRuntimeCheckArgs([]string{"--launch-nested"}); err == nil {
		t.Fatal("expected missing nested config error")
	}
}

func stubNestedProcessHooks(t *testing.T) {
	t.Helper()
	previousStart := startNestedHyprland
	previousRun := runCommand
	previousStartupTimeout := nestedStartupTimeout
	previousShutdownTimeout := nestedShutdownTimeout
	previousPollInterval := nestedPollInterval
	t.Cleanup(func() {
		startNestedHyprland = previousStart
		runCommand = previousRun
		nestedStartupTimeout = previousStartupTimeout
		nestedShutdownTimeout = previousShutdownTimeout
		nestedPollInterval = previousPollInterval
	})
}

func writeNestedTestConfig(t *testing.T, customGeneral string) (string, string) {
	t.Helper()
	root := t.TempDir()
	for _, directory := range []string{"conf.d", "custom"} {
		if err := os.MkdirAll(filepath.Join(root, directory), 0o700); err != nil {
			t.Fatalf("create nested config directory: %v", err)
		}
	}
	mainSource := strings.Join([]string{
		`require("./conf.d/general.lua")`,
		`require("./conf.d/execs.lua")`,
		`require("./custom/execs.lua")`,
		`require("./custom/general.lua")`,
		"",
	}, "\n")
	files := map[string]string{
		"hyprland.lua":       mainSource,
		"conf.d/general.lua": "hl.config({})\n",
		"conf.d/execs.lua":   `hl.on("hyprland.start", function() end)` + "\n",
		"custom/execs.lua":   `hl.on("hyprland.start", function() end)` + "\n",
		"custom/general.lua": customGeneral,
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write nested config %s: %v", name, err)
		}
	}
	return filepath.Join(root, "hyprland.lua"), mainSource
}
