package hyprctlcheck

import (
	"strings"
	"testing"
)

func TestDetectLiteralDPMSAssignments(t *testing.T) {
	for _, tt := range []struct {
		path, input, replacement string
	}{
		{"hypr/hypridle.conf", "\ton-timeout = /usr/bin/hyprctl  dispatch dpms off  # display off\r\n",
			"\ton-timeout = /usr/bin/hyprctl dispatch 'hl.dsp.dpms({ action = \"disable\" })'  # display off"},
		{"hypr/hypridle.conf", "on-resume=hyprctl dispatch dpms on",
			"on-resume=hyprctl dispatch 'hl.dsp.dpms({ action = \"enable\" })'"},
		{"hypr/conf.d/execs.conf", "exec-once = hyprctl dispatch dpms on",
			"exec-once = hyprctl dispatch 'hl.dsp.dpms({ action = \"enable\" })'"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			got := detect(tt.path, []byte("# configuration\n"+tt.input))
			if len(got) != 1 || got[0].Path != tt.path || got[0].Line != 2 || got[0].replacement != tt.replacement {
				t.Fatalf("unexpected patch finding: %#v", got)
			}
		})
	}
}

func TestDetectComplexCommandsForReview(t *testing.T) {
	for _, tt := range []struct{ path, input, suggestion string }{
		{"hypr/hypridle.conf", "on-resume = hyprctl dispatch dpms on && brightnessctl -r", "hl.dsp.dpms"},
		{"hypr/hypridle.conf", "on-resume = hyprctl dispatch dpms on eDP-1", "preserve any monitor"},
		{"hypr/conf.d/execs.conf", "exec = bash -c \"hyprctl dispatch dpms off\"", "hl.dsp.dpms"},
		{"hypr/conf.d/keybinds.conf", "bind = SUPER, 3, exec, hyprctl dispatch workspace 3", "workspace = \"3\""},
		{"waybar/config.jsonc", "  \"on-click-window\": \"hyprctl dispatch focuswindow address:{address}\",", "address:{address}"},
		{"hypr/custom/scripts/zoom.sh", "hyprctl keyword cursor:zoom_factor \"$zoom\"", "hl.config"},
		{"hypr/custom/scripts/snip.sh", "/usr/bin/hyprctl dispatch setprop \\\n  \"address:$addr\" stay_focused 0", "hl.dsp.window.set_prop"},
		{"hypr/custom/scripts/workspace.sh", "hyprctl \\\n  dispatch \"$1\" \"$workspace\"", "legacy dispatcher"},
		{"hypr/custom/scripts/cli.sh", "hyprctl --instance=503 dispatch workspace -1", "workspace = \"-1\""},
		{"hypr/custom/scripts/cli.sh", "hyprctl --batch 'keyword monitor auto; dispatch workspace 3'", "migrate its legacy subcommands"},
		{"hypr/custom/scripts/cli.sh", "hyprctl --batch \"$commands\"", "generated batch"},
		{"hypr/custom/scripts/tool.py", "subprocess.run([\"/usr/bin/hyprctl\", \"dispatch\", \"workspace\", \"3\"])", "workspace = \"3\""},
		{"hypr/lua/example.lua", "hl.exec_cmd(\"hyprctl dispatch dpms off\")", "hl.dsp.dpms"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			got := detect(tt.path, []byte(tt.input))
			if len(got) != 1 || got[0].Line != 1 || got[0].replacement != "" || !strings.Contains(got[0].Suggestion, tt.suggestion) {
				t.Fatalf("unexpected review finding: %#v", got)
			}
		})
	}
}

func TestDetectIgnoresModernCommandsAndComments(t *testing.T) {
	for _, tt := range []struct{ path, input string }{
		{"hypr/hypridle.conf", "on-timeout = hyprctl dispatch 'hl.dsp.dpms({ action = \"disable\" })' # hyprctl dispatch dpms off"},
		{"hypr/conf.d/execs.conf", "exec-once = echo ok # hyprctl dispatch workspace 3"},
		{"hypr/custom/scripts/cli.sh", "# /usr/bin/hyprctl dispatch dpms off\nhyprctl --batch 'clients; monitors'"},
		{"hypr/custom/scripts/cli.sh", "hyprctl -i 1 dispatch \\\n  \"hl.dsp.focus({ workspace = 3 })\"\nhyprctl eval 'hl.config({ [\"cursor.zoom_factor\"] = 2 })'"},
		{"hypr/custom/scripts/cli.sh", "hyprctl -j clients\nhyprctl reload\nhyprctl-not dispatch dpms off"},
		{"hypr/lua/hyprland.lua", "--[[\nhl.exec_cmd(\"hyprctl dispatch dpms off\")\n]]\n-- hyprctl keyword monitor"},
		{"waybar/config.jsonc", "/*\n\"on-click\": \"hyprctl dispatch workspace 1\"\n*/\n// \"on-click\": \"hyprctl dispatch workspace 3\""},
		{"hypr/custom/scripts/tool.py", "subprocess.run(['hyprctl', 'dispatch', 'hl.dsp.focus({ workspace = 3 })'])"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			if got := detect(tt.path, []byte(tt.input)); len(got) != 0 {
				t.Fatalf("unexpected findings: %#v", got)
			}
		})
	}
}
