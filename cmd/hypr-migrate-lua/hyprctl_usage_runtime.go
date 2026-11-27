package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/yhj945/hypr-migrate-lua/internal/hyprctlcheck"
)

var hyprlandInstanceSignature = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_-]*$")

func checkHyprctlRuntime(configHome string) hyprctlcheck.RuntimeEvidence {
	var evidence hyprctlcheck.RuntimeEvidence
	userConfigHome, err := os.UserConfigDir()
	if err != nil || filepath.Clean(userConfigHome) != configHome {
		return evidence
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		runtimeDir = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	if !filepath.IsAbs(runtimeDir) {
		return evidence
	}
	info, err := os.Stat(runtimeDir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return evidence
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != os.Getuid() {
		return evidence
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	query := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "hyprctl", args...)
		cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtimeDir)
		return cmd.Output()
	}
	output, err := query("-j", "instances")
	if err != nil {
		return evidence
	}
	var instances []hyprlandInstance
	if err := json.Unmarshal(output, &instances); err != nil {
		return evidence
	}
	signature := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if signature == "" && len(instances) == 1 {
		signature = instances[0].Instance
	}
	if !hyprlandInstanceSignature.MatchString(signature) {
		return evidence
	}
	for _, instance := range instances {
		if instance.Instance != signature || instance.PID <= 0 {
			continue
		}
		evidence.ConfigPath = runningHyprlandConfig(configHome, runtimeDir, instance.PID)
		if filepath.Ext(evidence.ConfigPath) != ".lua" {
			return evidence
		}
		output, err := query("-i", signature, "-j", "plugin", "list")
		if err == nil {
			evidence.LoadedPlugins = decodeLoadedPlugins(output)
		}
		return evidence
	}
	return evidence
}

func runningHyprlandConfig(configHome, runtimeDir string, pid int) string {
	proc := filepath.Join("/proc", strconv.Itoa(pid))
	exe, err := os.Readlink(filepath.Join(proc, "exe"))
	if err != nil || !strings.EqualFold(filepath.Base(exe), "Hyprland") {
		return ""
	}
	cmdline, err := os.ReadFile(filepath.Join(proc, "cmdline"))
	if err != nil || len(cmdline) == 0 {
		return ""
	}
	environ, err := os.ReadFile(filepath.Join(proc, "environ"))
	if err != nil {
		return ""
	}
	env := make(map[string]string)
	for _, entry := range strings.Split(string(environ), "\x00") {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			env[name] = value
		}
	}
	if filepath.Clean(env["XDG_RUNTIME_DIR"]) != filepath.Clean(runtimeDir) {
		return ""
	}
	args := strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")
	config := hyprlandLaunchConfig(args[1:], env)
	ext := filepath.Ext(config)
	if !filepath.IsAbs(config) || (ext != ".lua" && ext != ".conf") {
		return ""
	}
	config, err = filepath.EvalSymlinks(config)
	if err != nil {
		return ""
	}
	relative, err := filepath.Rel(configHome, config)
	if err != nil || !strings.HasPrefix(filepath.ToSlash(relative), "hypr/") {
		return ""
	}
	info, err := os.Stat(config)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return config
}

func hyprlandLaunchConfig(args []string, env map[string]string) string {
	var explicit string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--socket", "--wayland-fd", "--watchdog-fd", "--locked-cmd", "-c", "--config":
			if i+1 == len(args) {
				return ""
			}
			if args[i] == "-c" || args[i] == "--config" {
				explicit = args[i+1]
				if !filepath.IsAbs(explicit) {
					return ""
				}
			}
			i++
		case "--locked", "--i-am-really-stupid":
		default:
			// Safe mode and unrecognized launch options cannot prove the active entry.
			return ""
		}
	}
	if explicit != "" {
		return explicit
	}
	if config, ok := env["HYPRLAND_CONFIG"]; ok {
		return config
	}
	// The default path is inferred from the process's startup environment.
	if configHome := env["XDG_CONFIG_HOME"]; filepath.IsAbs(configHome) {
		return filepath.Join(configHome, "hypr", "hyprland.lua")
	}
	if home := env["HOME"]; filepath.IsAbs(home) {
		return filepath.Join(home, ".config", "hypr", "hyprland.lua")
	}
	return ""
}

func decodeLoadedPlugins(output []byte) map[string]bool {
	var plugins []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(output, &plugins); err != nil || plugins == nil {
		return nil
	}
	loaded := make(map[string]bool, len(plugins))
	for _, plugin := range plugins {
		if strings.TrimSpace(plugin.Name) == "" {
			return nil
		}
		loaded[plugin.Name] = true
	}
	return loaded
}
