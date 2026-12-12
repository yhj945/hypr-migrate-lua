package converter

import (
	"strings"
	"testing"
)

func TestConvertPreservesWindowRuleBlockFields(t *testing.T) {
	lua, report, err := Convert(ConversionInput{File: "rules.conf", Source: `windowrule {
    name = panel
    float = 1
    border_size = 0
    animation = slide right
    move = (monitor_w-window_w-12) (((monitor_h-window_h)/2)+2)
    match:class = ^(panel)$
    match:title = ^(Panel)$
}
windowrule {
    border_size = 1
    match:class = ^(editor)$
}
`})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	for _, want := range []string{
		`name = "panel"`, `float = true`, `border_size = 0`, `border_size = 1`,
		`animation = "slide right"`, `move = "(monitor_w-window_w-12) (((monitor_h-window_h)/2)+2)"`,
		`class = "^(panel)$"`, `title = "^(Panel)$"`, `class = "^(editor)$"`,
	} {
		if !strings.Contains(lua, want) {
			t.Errorf("expected Lua to contain %q, got:\n%s", want, lua)
		}
	}
	if report.Translated != 2 || report.Flagged != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestConvertWindowRuleWorkspace(t *testing.T) {
	lua, report, err := Convert(ConversionInput{File: "rules.conf", Source: `windowrule {
    name = session
    match:class = ^Remote$
    match:initial_title = negative:^(Remote|)$
    match:float = 0
    match:xwayland = 1
    workspace = name:远控
}
windowrulev2 {
    workspace = 1
    match:workspace = name:原
}
windowrule = match:workspace name:原, workspace name:远控 silent
windowrulev2 = workspace special:工具, class:^Remote$, workspace:name:原
windowrulev2 = workspace +1, workspace : name:原
workspace = name:远控, gapsout:5
`})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	want := `hl.window_rule({
    name = "session",
    match = {
        class = "^Remote$",
        initial_title = "negative:^(Remote|)$",
        float = "0",
        xwayland = "1",
    },
    workspace = "name:远控",
})
hl.window_rule({ workspace = "1", match = { workspace = "name:原" } })
hl.window_rule({ workspace = "name:远控 silent", match = { workspace = "name:原" } })
hl.window_rule({ workspace = "special:工具", match = { class = "^Remote$", workspace = "name:原" } })
hl.window_rule({ workspace = "+1", match = { workspace = "name:原" } })
hl.workspace_rule({ workspace = "name:远控", gaps_out = 5 })
`
	if lua != want {
		t.Errorf("unexpected Lua:\nwant:\n%s\ngot:\n%s", want, lua)
	}
	if report.Translated != 6 || report.Flagged != 0 {
		t.Errorf("unexpected report: %+v", report)
	}
}
