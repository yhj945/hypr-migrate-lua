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
