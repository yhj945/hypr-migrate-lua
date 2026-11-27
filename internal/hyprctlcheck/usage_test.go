package hyprctlcheck

import (
	"path/filepath"
	"testing"
)

func TestUsageClassifiesConfigImportsAndReferences(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"hypr/hyprland.lua":                   "-- require('./conf.d/unused.lua')\nrequire('./lua/release/hyprland.lua')\n",
		"hypr/lua/release/hyprland.lua":       "require('./lua/release/buttons.lua')\nlocal actions = require(\"modules.actions\")\n",
		"hypr/lua/release/buttons.lua":        "hl.plugin.hyprbars.add_button({\n    action = 'hyprctl dispatch killactive'\n})\n",
		"hypr/modules/actions.lua":            "hl.exec_cmd('hyprctl dispatch workspace 1')\nhl.exec_cmd('sh " + filepath.ToSlash(root) + "/hypr/custom/scripts/current.sh')\n-- hl.exec_cmd('" + filepath.ToSlash(root) + "/hypr/custom/scripts/zoom.sh')\nlocal zoom = '" + filepath.ToSlash(root) + "/hypr/custom/scripts/zoom.sh'\n",
		"hypr/conf.d/unused.lua":              "hl.exec_cmd('hyprctl dispatch workspace 2')\n",
		"hypr/hyprland.conf":                  "source = conf.d/old.conf\n",
		"hypr/conf.d/old.conf":                "exec-once = hyprctl dispatch dpms off\nbind = SUPER, B, exec, $XDG_CONFIG_HOME/hypr/custom/scripts/former.sh\n",
		"hypr/custom/scripts/current.sh":      "hyprctl dispatch workspace 3\n",
		"hypr/custom/scripts/former.sh":       "hyprctl dispatch \"$1\" \"$2\"\n",
		"hypr/custom/scripts/zoom.sh":         "hyprctl keyword cursor:zoom_factor 2\n",
		"hypr/custom/scripts/test_blocked.py": "blocked = [['hyprctl', 'keyword', 'monitor', 'example']]\n",
		"hypr/hypridle.conf":                  "on-resume = hyprctl dispatch dpms on\n",
	}
	for name, content := range files {
		writeFixture(t, root, name, content)
	}
	report, err := Scan(root, RuntimeEvidence{
		ConfigPath: filepath.Join(root, "hypr/hyprland.lua"), LoadedPlugins: map[string]bool{},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Usage{
		"hypr/lua/release/buttons.lua":        UsageInactivePlugin,
		"hypr/modules/actions.lua":            UsageCurrent,
		"hypr/conf.d/unused.lua":              UsageUnknown,
		"hypr/conf.d/old.conf":                UsageLegacy,
		"hypr/custom/scripts/current.sh":      UsageCurrent,
		"hypr/custom/scripts/former.sh":       UsageLegacy,
		"hypr/custom/scripts/zoom.sh":         UsageUnknown,
		"hypr/custom/scripts/test_blocked.py": UsageTest,
		"hypr/hypridle.conf":                  UsageCurrent,
	}
	for _, finding := range report.Findings {
		if finding.Usage != want[finding.Path] || finding.UsageReason == "" {
			t.Errorf("got %s with reason %q for %s, want %s", finding.Usage, finding.UsageReason, finding.Path, want[finding.Path])
		}
		delete(want, finding.Path)
	}
	if len(want) != 0 {
		t.Errorf("missing findings: %v", want)
	}
}

func TestUsageNeedsMatchingRuntimeForPluginStatus(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "hypr/hyprland.lua", "hl.plugin.hyprbars.add_button({ action = 'hyprctl dispatch killactive' })\n")
	entry := filepath.Join(root, "hypr/hyprland.lua")
	for _, tc := range []struct {
		name    string
		runtime RuntimeEvidence
		want    Usage
	}{
		{"offline", RuntimeEvidence{}, UsageUnknown},
		{"unknown list", RuntimeEvidence{ConfigPath: entry}, UsageUnknown},
		{"missing entry evidence", RuntimeEvidence{LoadedPlugins: map[string]bool{}}, UsageUnknown},
		{"different config", RuntimeEvidence{ConfigPath: filepath.Join(t.TempDir(), "hyprland.lua"), LoadedPlugins: map[string]bool{}}, UsageUnknown},
		{"plugin loaded", RuntimeEvidence{ConfigPath: entry, LoadedPlugins: map[string]bool{"hyprbars": true}}, UsageCurrent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := Scan(root, tc.runtime)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Findings) != 1 || report.Findings[0].Usage != tc.want {
				t.Fatalf("findings = %+v, want one %s", report.Findings, tc.want)
			}
		})
	}
}

func TestUsageRespectsAnExplicitLegacyEntrypoint(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "hypr/hyprland.lua", "hl.exec_cmd('hyprctl dispatch workspace 1')\n")
	writeFixture(t, root, "hypr/hyprland.conf", "source = conf.d/legacy.conf\n")
	writeFixture(t, root, "hypr/conf.d/legacy.conf", "exec = hyprctl dispatch workspace 1\n")
	report, err := Scan(root, RuntimeEvidence{ConfigPath: filepath.Join(root, "hypr/hyprland.conf")})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 2 || report.Findings[0].Usage != UsageCurrent || report.Findings[1].Usage != UsageUnknown {
		t.Fatalf("expected legacy config current, Lua entry unknown: %+v", report.Findings)
	}
}
