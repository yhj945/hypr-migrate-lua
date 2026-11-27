package main

import "testing"

func TestHyprlandLaunchConfig(t *testing.T) {
	env := map[string]string{
		"HOME":            "/home/example",
		"XDG_CONFIG_HOME": "/home/example/config",
		"HYPRLAND_CONFIG": "/home/example/config/hypr/alternate.lua",
	}
	if got := hyprlandLaunchConfig([]string{"--watchdog-fd", "4", "--config", "/home/example/config/hypr/custom.conf"}, env); got != "/home/example/config/hypr/custom.conf" {
		t.Errorf("argument did not override HYPRLAND_CONFIG: %q", got)
	}
	if got := hyprlandLaunchConfig(nil, env); got != env["HYPRLAND_CONFIG"] {
		t.Errorf("did not recognize HYPRLAND_CONFIG: %q", got)
	}
	delete(env, "HYPRLAND_CONFIG")
	if got := hyprlandLaunchConfig([]string{"--watchdog-fd", "4"}, env); got != "/home/example/config/hypr/hyprland.lua" {
		t.Errorf("wrong default path for XDG_CONFIG_HOME: %q", got)
	}
	if got := hyprlandLaunchConfig([]string{"--safe-mode"}, env); got != "" {
		t.Errorf("incorrectly used the default path in safe mode: %q", got)
	}
}

func TestDecodeLoadedPluginsDistinguishesEmptyFromUnavailable(t *testing.T) {
	if got := decodeLoadedPlugins([]byte("[]")); got == nil || len(got) != 0 {
		t.Errorf("confirmed empty plugin list: got %#v", got)
	}
	if got := decodeLoadedPlugins([]byte("[{\"name\":\"hyprbars\"}]")); !got["hyprbars"] {
		t.Errorf("confirmed hyprbars loaded: got %#v", got)
	}
	for _, invalid := range []string{"not JSON", "null", "[{}]"} {
		if got := decodeLoadedPlugins([]byte(invalid)); got != nil {
			t.Errorf("treated %q as trusted plugin evidence: %#v", invalid, got)
		}
	}
}
