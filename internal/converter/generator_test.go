package converter

import (
	"strings"
	"testing"
)

func TestGenerateConfigSection(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    gaps_in = 4\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    general = {\n        gaps_in = 4,\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated == 0 {
		t.Fatalf("expected translated count, got %+v", report)
	}
}

func TestGenerateQuotesNonIdentifierKey(t *testing.T) {
	input := ConversionInput{File: "decoration.conf", Source: "decoration {\n    col-active-border = rgba(ffffffff)\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    decoration = {\n        [\"col-active-border\"] = \"rgba(ffffffff)\",\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateEscapesQuotedStringValue(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    label = say \"hi\" \\ now\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    general = {\n        label = \"say \\\"hi\\\" \\\\ now\",\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGeneratePreservesUnicodeStringValue(t *testing.T) {
	input := ConversionInput{File: "plugin.conf", Source: "plugin {\n    icon = \\U000f05ad\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    plugin = {\n        icon = \"\\\\U000f05ad\",\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGeneratePluginConfigWithHyprbarsButtons(t *testing.T) {
	input := ConversionInput{File: "plugins.conf", Source: "plugin {\n    hyprbars {\n        bar_height = 20\n        hyprbars-button = rgb(ff4040), 10, X, hyprctl dispatch killactive\n        hyprbars-button = rgb(eeee11), 10, _, hyprctl dispatch fullscreen 1, rgb(000000)\n    }\n    hyprexpo {\n        columns = 3\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "if hl.plugin.hyprbars ~= nil then\n" +
		"    hl.config({\n" +
		"        plugin = {\n" +
		"            hyprbars = {\n" +
		"                bar_height = 20,\n" +
		"            },\n" +
		"        },\n" +
		"    })\n" +
		"    hl.plugin.hyprbars.add_button({ bg_color = \"rgb(ff4040)\", size = 10, icon = \"X\", action = \"hyprctl dispatch killactive\" })\n" +
		"    hl.plugin.hyprbars.add_button({ bg_color = \"rgb(eeee11)\", size = 10, icon = \"_\", action = \"hyprctl dispatch fullscreen 1\", fg_color = \"rgb(000000)\" })\n" +
		"end\n" +
		"if hl.plugin.hyprexpo ~= nil then\n" +
		"    hl.config({\n" +
		"        plugin = {\n" +
		"            hyprexpo = {\n" +
		"                columns = 3,\n" +
		"            },\n" +
		"        },\n" +
		"    })\n" +
		"end\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 6 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGeneratePluginConfigFlagsUnknownDuplicateKey(t *testing.T) {
	input := ConversionInput{File: "plugins.conf", Source: "plugin {\n    example {\n        option = 1\n        option = 2\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	if !strings.Contains(lua, "TODO: manual review") || strings.Contains(lua, "hl.config") {
		t.Fatalf("duplicate plugin key was not safely flagged:\n%s", lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateTopLevelCommentBlankAndDirective(t *testing.T) {
	input := ConversionInput{File: "hyprland.conf", Source: "# note\n\nunsupported-directive\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- note\n\n-- TODO: manual review — unsupported directive\n-- unsupported-directive\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Flagged != 1 || len(report.Notes) != 1 {
		t.Fatalf("expected one flagged directive, got %+v", report)
	}
}

func TestGeneratePermissionDirective(t *testing.T) {
	input := ConversionInput{File: "permissions.conf", Source: "permission = /usr/bin/grim, screencopy, allow\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.permission({ binary = \"/usr/bin/grim\", type = \"screencopy\", mode = \"allow\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGeneratePermissionDirectiveNeedsKnownMode(t *testing.T) {
	input := ConversionInput{File: "permissions.conf", Source: "permission = /usr/bin/grim, screencopy, maybe\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- permission = /usr/bin/grim, screencopy, maybe\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGeneratePermissionDirectiveWithAmbiguousCommaNeedsManualReview(t *testing.T) {
	input := ConversionInput{File: "permissions.conf", Source: "permission = ^(grim|slurp,.*)$, screencopy, allow\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- permission = ^(grim|slurp,.*)$, screencopy, allow\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateSourceDirective(t *testing.T) {
	input := ConversionInput{File: "hyprland.conf", Source: "source=~/.config/hypr/conf.d/env.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "require(\"./conf.d/env.lua\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateSourceDirectiveFromAbsolutePath(t *testing.T) {
	input := ConversionInput{File: "/home/example/.config/hypr/hyprland.conf", Source: "source=/home/example/.config/hypr/conf.d/env.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "require(\"./conf.d/env.lua\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateRelativeSourceDirectiveFromNestedFile(t *testing.T) {
	input := ConversionInput{File: "conf.d/main.conf", Source: "source=../custom/env.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "require(\"./custom/env.lua\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateRelativeSourceDirectiveFromAbsoluteNestedFile(t *testing.T) {
	input := ConversionInput{File: "/home/example/.config/hypr/conf.d/main.conf", Source: "source=../custom/env.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "require(\"./custom/env.lua\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateAbsoluteSourceDirectiveFromNestedFileUsesRelativeLuaPath(t *testing.T) {
	input := ConversionInput{File: "/home/example/.config/hypr/conf.d/colors.conf", Source: "source=~/.config/hypr/themes/mocha.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "require(\"./themes/mocha.lua\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateSourceDirectiveSkipsNonHyprlandToolConfig(t *testing.T) {
	input := ConversionInput{File: "hyprland.conf", Source: "source=hyprpaper.conf\nsource=hypridle.conf\nsource=hyprlock.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- source=hyprpaper.conf\n-- TODO: manual review — unsupported directive\n-- source=hypridle.conf\n-- TODO: manual review — unsupported directive\n-- source=hyprlock.conf\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 3 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateSourceDirectiveFlagsPathEscapingConfigRoot(t *testing.T) {
	input := ConversionInput{File: "hyprland.conf", Source: "source=../../outside.conf\nsource=~/.config/hypr/../../outside.conf\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- source=../../outside.conf\n-- TODO: manual review — unsupported directive\n-- source=~/.config/hypr/../../outside.conf\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateEnvDirective(t *testing.T) {
	input := ConversionInput{File: "env.conf", Source: "env = XCURSOR_SIZE,24\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.env(\"XCURSOR_SIZE\", \"24\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateEnvdDirectiveFlagsManualReview(t *testing.T) {
	input := ConversionInput{File: "env.conf", Source: "envd = XDG_CURRENT_DESKTOP,Hyprland\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.env(\"XDG_CURRENT_DESKTOP\", \"Hyprland\")\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 1 || len(report.Notes) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Notes[0].Text != "envd systemd/dbus propagation requires manual review" {
		t.Fatalf("unexpected note: %+v", report.Notes[0])
	}
}

func TestGenerateExecDirectives(t *testing.T) {
	input := ConversionInput{File: "execs.conf", Source: "exec = notify-send hello\nexec-once = waybar\nexec-shutdown = systemctl --user stop waybar\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.exec_cmd(\"notify-send hello\")\nhl.on(\"hyprland.start\", function()\n    hl.exec_cmd(\"waybar\")\nend)\nhl.on(\"hyprland.shutdown\", function()\n    hl.exec_cmd(\"systemctl --user stop waybar\")\nend)\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateExecrOnceNeedsManualReview(t *testing.T) {
	input := ConversionInput{File: "execs.conf", Source: "execr-once = waybar\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- execr-once = waybar\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateMonitorDirective(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "monitor=,preferred,auto,1,transform, 0\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.monitor({ output = \"\", mode = \"preferred\", position = \"auto\", scale = 1, transform = 0 })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateMonitorDirectiveNeedsPairedOptions(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "monitor=,preferred,auto,1,transform\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- monitor=,preferred,auto,1,transform\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateMonitorDirectiveNeedsOptionKey(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "monitor=,preferred,auto,1,,0\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- monitor=,preferred,auto,1,,0\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateVariableAndBindDirectives(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "$mainMod = SUPER\nbind=$mainMod, Y, exec, wezterm\nbinde=,h,resizeactive,-10 0\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "mainMod = \"SUPER\"\nhl.bind(\"SUPER + Y\", hl.dsp.exec_cmd(\"wezterm\"))\nhl.bind(\"h\", hl.dsp.window.resize({ x = -10, y = 0, relative = true }), { repeating = true })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateBindAcceptsSpaceSeparatedModifiers(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "$mainMod = SUPER\nbind=$mainMod SHIFT, Q, exec, wezterm\nbind=SUPER SHIFT, C, killactive\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "mainMod = \"SUPER\"\nhl.bind(\"SUPER + SHIFT + Q\", hl.dsp.exec_cmd(\"wezterm\"))\nhl.bind(\"SUPER + SHIFT + C\", hl.dsp.window.close())\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateNormalizesLiteralBindModifierNames(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bind=Ctrl+Super, R, exec, hyprctl reload\nbind=Super+Alt, P, pin\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"CTRL + SUPER + R\", hl.dsp.exec_cmd(\"hyprctl reload\"))\nhl.bind(\"SUPER + ALT + P\", hl.dsp.window.pin())\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateNormalizesVariableBindModifierNames(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "$mainMod = super\nbind=$mainMod, Q, exec, wezterm\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "mainMod = \"super\"\nhl.bind(\"SUPER + Q\", hl.dsp.exec_cmd(\"wezterm\"))\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateNormalizesMultiModifierVariableBindNames(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "$mainMod = super shift\n$altMod = SUPER alt\n$comboMod = Super+Alt\nbind=$mainMod, Q, exec, wezterm\nbind=$altMod, P, pin\nbind=$comboMod, R, exec, hyprctl reload\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "mainMod = \"super shift\"\naltMod = \"SUPER alt\"\ncomboMod = \"Super+Alt\"\nhl.bind(\"SUPER + SHIFT + Q\", hl.dsp.exec_cmd(\"wezterm\"))\nhl.bind(\"SUPER + ALT + P\", hl.dsp.window.pin())\nhl.bind(\"SUPER + ALT + R\", hl.dsp.exec_cmd(\"hyprctl reload\"))\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 6 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateUnknownVariableBindNeedsManualReview(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bind=$mainMod, Y, exec, wezterm\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- bind=$mainMod, Y, exec, wezterm\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateSubmapDirectiveGroupsBinds(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "submap=resize\nbinde=,h,resizeactive,-10 0\nbind=,escape,submap,reset\nsubmap=reset\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.define_submap(\"resize\", function()\n    hl.bind(\"h\", hl.dsp.window.resize({ x = -10, y = 0, relative = true }), { repeating = true })\n    hl.bind(\"escape\", hl.dsp.submap(\"reset\"))\nend)\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 4 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateNoArgumentBindDispatchers(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bindm=SUPER,mouse:272,movewindow\nbind=SUPER,P,pin\nbind=ALT,TAB,cyclenext\nbind=SUPER,mouse_up,movetoworkspace,+1\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"SUPER + mouse:272\", hl.dsp.window.drag(), { mouse = true })\nhl.bind(\"SUPER + P\", hl.dsp.window.pin())\nhl.bind(\"ALT + TAB\", hl.dsp.window.cycle_next())\nhl.bind(\"SUPER + mouse_up\", hl.dsp.window.move({ workspace = \"+1\" }))\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 4 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateWindowMoveAndFullscreenStateUseLuaTables(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bind=SUPER,left,movewindow,l\nbind=SUPER,right,movewindow,r\nbind=SUPER,up,movewindow,u\nbind=SUPER,down,movewindow,d\nbind=SUPER,F,fullscreenstate,0 3\nbind=Ctrl+Super,Backslash,resizeactive,exact 640 480\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"SUPER + left\", hl.dsp.window.move({ direction = \"left\" }))\nhl.bind(\"SUPER + right\", hl.dsp.window.move({ direction = \"right\" }))\nhl.bind(\"SUPER + up\", hl.dsp.window.move({ direction = \"up\" }))\nhl.bind(\"SUPER + down\", hl.dsp.window.move({ direction = \"down\" }))\nhl.bind(\"SUPER + F\", hl.dsp.window.fullscreen_state({ internal = 0, client = 3 }))\nhl.bind(\"CTRL + SUPER + Backslash\", hl.dsp.window.resize({ x = 640, y = 480 }))\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 6 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateFullscreenAndWorkspaceBinds(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: `bind = SUPER, D, fullscreen, 1
bind = SUPER, F, fullscreen, 0
bind = SUPER SHIFT, F, fullscreen, 0 unset
bind = SUPER, Left, workspace, -1
bind = SUPER, 2, workspace, 2
bind = SUPER SHIFT, Left, movetoworkspacesilent, -1
bind = SUPER SHIFT, S, movetoworkspacesilent, special
bind = SUPER SHIFT, 2, movetoworkspace, 2
`}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := `hl.bind("SUPER + D", hl.dsp.window.fullscreen({ mode = "maximized" }))
hl.bind("SUPER + F", hl.dsp.window.fullscreen({ mode = "fullscreen" }))
hl.bind("SUPER + SHIFT + F", hl.dsp.window.fullscreen({ mode = "fullscreen", action = "unset" }))
hl.bind("SUPER + Left", hl.dsp.focus({ workspace = "-1" }))
hl.bind("SUPER + 2", hl.dsp.focus({ workspace = 2 }))
hl.bind("SUPER + SHIFT + Left", hl.dsp.window.move({ workspace = "-1", follow = false }))
hl.bind("SUPER + SHIFT + S", hl.dsp.window.move({ workspace = "special", follow = false }))
hl.bind("SUPER + SHIFT + 2", hl.dsp.window.move({ workspace = 2 }))
`
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 8 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateLongPressAndInhibitBypassBindFlags(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bindo=SUPER,X,exec,playerctl next\nbindp=SUPER,Y,exec,notify-send bypass\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"SUPER + X\", hl.dsp.exec_cmd(\"playerctl next\"), { long_press = true })\nhl.bind(\"SUPER + Y\", hl.dsp.exec_cmd(\"notify-send bypass\"), { dont_inhibit = true })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateAdditionalBindFlags(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bindc=SUPER,C,exec,click\nbindg=SUPER,G,exec,drag\nbinds=SUPER,S,exec,separate\nbindu=SUPER,U,exec,universal\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"SUPER + C\", hl.dsp.exec_cmd(\"click\"), { click = true })\nhl.bind(\"SUPER + G\", hl.dsp.exec_cmd(\"drag\"), { drag = true })\nhl.bind(\"SUPER + S\", hl.dsp.exec_cmd(\"separate\"), { separate = true })\nhl.bind(\"SUPER + U\", hl.dsp.exec_cmd(\"universal\"), { submap_universal = true })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 4 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateUnknownBindFlagNeedsManualReview(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bindz=SUPER,Z,exec,unknown\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- bindz=SUPER,Z,exec,unknown\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateAdditionalDispatchers(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bind=SUPER,E,exit\nbind=SUPER,P,pseudo\nbind=SUPER,K,kill\nbind=SUPER,F,forcekillactive\nbind=SUPER,R,forcerendererreload\nbind=SUPER,I,forceidle\nbind=SUPER,G,togglegroup\nbind=SUPER,N,groupnext\nbind=SUPER,C,moveCursor,10 20\nbind=SUPER,S,swapwindow,l\nbind=SUPER,T,tagwindow,work\nbind=SUPER,O,setprop,active opaque force 1\nbind=SUPER,Q,sendshortcut,SUPER,Q,class:kitty\nbind=SUPER,W,renameworkspace,1 dev\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"SUPER + E\", hl.dsp.exit())\nhl.bind(\"SUPER + P\", hl.dsp.window.pseudo())\nhl.bind(\"SUPER + K\", hl.dsp.window.kill())\nhl.bind(\"SUPER + F\", hl.dsp.window.kill())\nhl.bind(\"SUPER + R\", hl.dsp.force_renderer_reload())\nhl.bind(\"SUPER + I\", hl.dsp.force_idle())\nhl.bind(\"SUPER + G\", hl.dsp.group.toggle())\nhl.bind(\"SUPER + N\", hl.dsp.group.next())\nhl.bind(\"SUPER + C\", hl.dsp.cursor.move(\"10 20\"))\nhl.bind(\"SUPER + S\", hl.dsp.window.swap({ direction = \"l\" }))\nhl.bind(\"SUPER + T\", hl.dsp.window.tag(\"work\"))\nhl.bind(\"SUPER + O\", hl.dsp.window.set_prop(\"active opaque force 1\"))\nhl.bind(\"SUPER + Q\", hl.dsp.send_shortcut(\"SUPER,Q,class:kitty\"))\nhl.bind(\"SUPER + W\", hl.dsp.workspace.rename(\"1 dev\"))\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 14 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateVariableReferencesInDirectiveValues(t *testing.T) {
	input := ConversionInput{File: "execs.conf", Source: "$terminal = kitty\nexec = $terminal --title main\nbind=SUPER,Return,exec,$terminal\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "terminal = \"kitty\"\nhl.exec_cmd(terminal .. \" --title main\")\nhl.bind(\"SUPER + Return\", hl.dsp.exec_cmd(terminal))\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateBindExecPreservesShellVariables(t *testing.T) {
	input := ConversionInput{File: "keybinds.conf", Source: "bindd=Super+Shift,T,Character recognition,exec,grim -g \"$(slurp $SLURP_ARGS)\" \"tmp.png\"\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.bind(\"SUPER + SHIFT + T\", hl.dsp.exec_cmd(\"grim -g \\\"$(slurp $SLURP_ARGS)\\\" \\\"tmp.png\\\"\"), { desc = \"Character recognition\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateExecSpawnRules(t *testing.T) {
	input := ConversionInput{File: "execs.conf", Source: "exec-once = [workspace 2 silent; float] kitty\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.on(\"hyprland.start\", function()\n    hl.exec_cmd(\"kitty\", { \"workspace 2 silent\", \"float\" })\nend)\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateExecSpawnRulesRequireCommand(t *testing.T) {
	input := ConversionInput{File: "execs.conf", Source: "exec-once = [workspace 2 silent]\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported directive\n-- exec-once = [workspace 2 silent]\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateRuleDirectives(t *testing.T) {
	input := ConversionInput{File: "rules.conf", Source: "workspace = special:special, gapsout:30\nlayerrule = ignore_alpha 0.5, match:namespace launcher\nwindowrulev2 = float, class:^(kitty)$\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.workspace_rule({ workspace = \"special:special\", gaps_out = 30 })\nhl.layer_rule({ ignore_alpha = 0.5, match = { namespace = \"launcher\" } })\nhl.window_rule({ float = true, match = { class = \"^(kitty)$\" } })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateLegacyRuleDirectives(t *testing.T) {
	input := ConversionInput{File: "rules.conf", Source: "layerrule = blur, waybar\nwindowrule = float, kitty\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.layer_rule({ blur = true, match = { namespace = \"waybar\" } })\nhl.window_rule({ float = true, match = { class = \"kitty\" } })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateGestureDirective(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "gesture = 3, horizontal, workspace, swipe\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.gesture({ fingers = 3, direction = \"horizontal\", action = \"workspace\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateGestureDispatcherExecDirective(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "gesture = 3, down, dispatcher, exec, kitty\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.gesture({ fingers = 3, direction = \"down\", action = function() hl.exec_cmd(\"kitty\") end })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateBezierAndAnimationDirectives(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "bezier = expressiveFastSpatial, 0.42, 1.67, 0.21, 0.90\nanimation = windows, 1, 4, expressiveFastSpatial, popin 80%\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.curve(\"expressiveFastSpatial\", { type = \"bezier\", points = { { 0.42, 1.67 }, { 0.21, 0.90 } } })\nhl.animation({ leaf = \"windows\", enabled = true, speed = 4, bezier = \"expressiveFastSpatial\", style = \"popin 80%\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateStripsInlineCommentFromKeyValue(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    allow_tearing = true # enables immediate window rule\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    general = {\n        allow_tearing = true,\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateBoolishConfigValue(t *testing.T) {
	input := ConversionInput{File: "input.conf", Source: "input {\n    natural_scroll = yes\n    no_border = off\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    input = {\n        natural_scroll = true,\n        no_border = false,\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateNumericConfigValueStaysNumeric(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    gaps_in = 1\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    general = {\n        gaps_in = 1,\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateQuotesLuaKeywordKey(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    function = enabled\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    general = {\n        [\"function\"] = \"enabled\",\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateQuotesNonASCIIKey(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    名称 = enabled\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    general = {\n        [\"名称\"] = \"enabled\",\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateNestsDottedConfigKeys(t *testing.T) {
	input := ConversionInput{File: "decoration.conf", Source: "decoration {\n    col.active_border = rgba(ffffffff)\n    col.inactive_border = rgba(000000ff)\n}\n"}
	lua, _, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    decoration = {\n        col = {\n            active_border = \"rgba(ffffffff)\",\n            inactive_border = \"rgba(000000ff)\",\n        },\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
}

func TestGenerateDeviceSections(t *testing.T) {
	input := ConversionInput{File: "devices.conf", Source: "device:epic-mouse-v1 {\n    sensitivity = -0.5\n}\ndevice {\n    name = keyboard-main\n    kb_layout = us\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.device({ name = \"epic-mouse-v1\", sensitivity = -0.5 })\nhl.device({ name = \"keyboard-main\", kb_layout = \"us\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateMonitorV2Section(t *testing.T) {
	input := ConversionInput{File: "monitors.conf", Source: "monitorv2 {\n    output = eDP-1\n    mode = 1920x1080@60\n    position = 0x0\n    scale = 1\n    transform = 0\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.monitor({ output = \"eDP-1\", mode = \"1920x1080@60\", position = \"0x0\", scale = 1, transform = 0 })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateRuleSections(t *testing.T) {
	input := ConversionInput{File: "rules.conf", Source: "windowrule {\n    name = float-kitty\n    match:class = ^(kitty)$\n    float = on\n}\nlayerrule {\n    name = blur-waybar\n    match:namespace = waybar\n    blur = yes\n}\nworkspace {\n    workspace = special:special\n    gapsout = 30\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.window_rule({\n" +
		"    name = \"float-kitty\",\n" +
		"    match = {\n" +
		"        class = \"^(kitty)$\",\n" +
		"    },\n" +
		"    float = true,\n" +
		"})\n" +
		"hl.layer_rule({\n" +
		"    name = \"blur-waybar\",\n" +
		"    match = {\n" +
		"        namespace = \"waybar\",\n" +
		"    },\n" +
		"    blur = true,\n" +
		"})\n" +
		"hl.workspace_rule({ workspace = \"special:special\", gaps_out = 30 })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateLongNamedRuleSectionUsesMultilineFormatting(t *testing.T) {
	input := ConversionInput{File: "rules.conf", Source: "windowrule {\n    name = windowrule-8\n    float = on\n    match:class = .*plasmawindowed.*\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.window_rule({\n" +
		"    name = \"windowrule-8\",\n" +
		"    float = true,\n" +
		"    match = {\n" +
		"        class = \".*plasmawindowed.*\",\n" +
		"    },\n" +
		"})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateRuleSectionInfersSingleDimensionSize(t *testing.T) {
	input := ConversionInput{File: "rules.conf", Source: "windowrule {\n    name = pavucontrol\n    float = on\n    size = (monitor_w*0.45)\n    match:class = ^(pavucontrol)$\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.window_rule({\n" +
		"    name = \"pavucontrol\",\n" +
		"    float = true,\n" +
		"    -- TODO: inferred missing size height \"(monitor_h*0.45)\" from width \"(monitor_w*0.45)\"; review before use\n" +
		"    size = { \"(monitor_w*0.45)\", \"(monitor_h*0.45)\" },\n" +
		"    match = {\n" +
		"        class = \"^(pavucontrol)$\",\n" +
		"    },\n" +
		"})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if len(report.Notes) != 1 || report.Notes[0].Line != 4 || !strings.Contains(report.Notes[0].Text, "inferred missing window-rule size height") {
		t.Fatalf("missing inference report note: %+v", report)
	}
}

func TestInferSizeHeight(t *testing.T) {
	tests := map[string]string{
		"(monitor_w*0.45)":             "(monitor_h*0.45)",
		"(window_w*0.50)":              "(window_h*0.50)",
		"(monitor_w-window_w-40)":      "(monitor_h-window_h-40)",
		"800":                          "window_h",
		"preferred_existing_dimension": "window_h",
	}
	for width, want := range tests {
		if got := inferredSizeHeight(width); got != want {
			t.Errorf("inferredSizeHeight(%q) = %q, want %q", width, got, want)
		}
	}
}

func TestGenerateRuleSectionPreservesTwoDimensionSize(t *testing.T) {
	input := ConversionInput{File: "rules.conf", Source: "windowrule {\n    size = (monitor_w*0.45) (monitor_h*0.40)\n    match:class = ^(pavucontrol)$\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.window_rule({\n" +
		"    size = \"(monitor_w*0.45) (monitor_h*0.40)\",\n" +
		"    match = {\n" +
		"        class = \"^(pavucontrol)$\",\n" +
		"    },\n" +
		"})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 1 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateAnimationsSectionDirectives(t *testing.T) {
	input := ConversionInput{File: "animations.conf", Source: "animations {\n    bezier = expressive, 0.42, 1.67, 0.21, 0.90\n    animation = windows, 1, 4, expressive, popin 80%\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.curve(\"expressive\", { type = \"bezier\", points = { { 0.42, 1.67 }, { 0.21, 0.90 } } })\nhl.animation({ leaf = \"windows\", enabled = true, speed = 4, bezier = \"expressive\", style = \"popin 80%\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateAnimationsSectionMixesConfigAndDirectives(t *testing.T) {
	input := ConversionInput{File: "animations.conf", Source: "animations {\n    enabled = true\n    bezier = expressive, 0.42, 1.67, 0.21, 0.90\n    animation = windows, 1, 4, expressive, popin 80%\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    animations = {\n        enabled = true,\n    },\n})\nhl.curve(\"expressive\", { type = \"bezier\", points = { { 0.42, 1.67 }, { 0.21, 0.90 } } })\nhl.animation({ leaf = \"windows\", enabled = true, speed = 4, bezier = \"expressive\", style = \"popin 80%\" })\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 3 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateUnsupportedSectionCommentsEveryOriginalLine(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "badsection {\n    unsupported-directive\n    key = value\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported section\n-- badsection {\n--     unsupported-directive\n--     key = value\n-- }\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateConfigSectionFlagsUnsupportedDirectiveChild(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    gaps_in = 4\n    exec = echo lost\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported section\n-- general {\n--     gaps_in = 4\n--     exec = echo lost\n-- }\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateUnsupportedSectionIncludesNestedOriginalLines(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    nested {\n        exec = echo lost\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported section\n-- general {\n--     nested {\n--         exec = echo lost\n--     }\n-- }\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateConfigSectionRejectsEmptyNestedSection(t *testing.T) {
	input := ConversionInput{File: "general.conf", Source: "general {\n    nested {\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported section\n-- general {\n--     nested {\n--     }\n-- }\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGeneratePrunesNormalizedEmptyNestedSection(t *testing.T) {
	input := ConversionInput{File: "decoration.conf", Source: "decoration {\n    rounding = 10\n    shadow {\n        ignore_window = true\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    decoration = {\n        rounding = 10,\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGeneratePrunesNormalizedShadowWithOnlyCommentsRemaining(t *testing.T) {
	input := ConversionInput{File: "decoration.conf", Source: "decoration {\n    rounding = 10\n    shadow {\n        # old behavior\n        ignore_window = true\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "hl.config({\n    decoration = {\n        rounding = 10,\n    },\n})\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 2 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateDoesNotPruneHandwrittenEmptyShadowSection(t *testing.T) {
	input := ConversionInput{File: "decoration.conf", Source: "decoration {\n    rounding = 10\n    shadow {\n    }\n}\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported section\n-- decoration {\n--     rounding = 10\n--     shadow {\n--     }\n-- }\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestGenerateTopLevelKeyValueNeedsManualReview(t *testing.T) {
	input := ConversionInput{File: "hyprland.conf", Source: "unexpected = value\n"}
	lua, report, err := Convert(input)
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := "-- TODO: manual review — unsupported top-level key/value\n-- unexpected = value\n"
	if lua != want {
		t.Fatalf("unexpected Lua output:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 0 || report.Flagged != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}
