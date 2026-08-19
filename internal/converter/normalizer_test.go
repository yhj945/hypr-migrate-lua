package converter

import "testing"

func TestNormalizeMiscVFR(t *testing.T) {
	nodes := []Node{Section{baseNode: baseNode{pos: Position{File: "general.conf", Line: 1}}, Name: "misc", Body: []Node{
		KeyValue{baseNode: baseNode{pos: Position{File: "general.conf", Line: 2}}, Section: []string{"misc"}, Key: "vfr", Value: "1", Comment: "preserve me"},
	}}}

	out, report := normalize(nodes)
	if len(out) != 1 {
		t.Fatalf("expected one node, got %d", len(out))
	}
	section := out[0].(Section)
	if section.Name != "debug" {
		t.Fatalf("expected debug section, got %q", section.Name)
	}
	if len(section.Body) != 1 {
		t.Fatalf("expected one debug body node, got %+v", section.Body)
	}
	kv := section.Body[0].(KeyValue)
	if kv.Key != "vfr" || kv.Value != "true" {
		t.Fatalf("expected vfr=true, got %+v", kv)
	}
	if len(kv.Section) != 1 || kv.Section[0] != "misc" || kv.Comment != "preserve me" {
		t.Fatalf("expected KeyValue metadata to be preserved, got %+v", kv)
	}
	if report.Translated != 1 {
		t.Fatalf("expected one translated line, got %+v", report)
	}
}

func TestNormalizeLeavesNestedMiscVFR(t *testing.T) {
	nodes := []Node{Section{baseNode: baseNode{pos: Position{File: "general.conf", Line: 1}}, Name: "group", Body: []Node{
		Section{baseNode: baseNode{pos: Position{File: "general.conf", Line: 2}}, Name: "misc", Body: []Node{
			KeyValue{baseNode: baseNode{pos: Position{File: "general.conf", Line: 3}}, Key: "vfr", Value: "1"},
		}},
	}}}

	out, report := normalize(nodes)
	group := out[0].(Section)
	misc := group.Body[0].(Section)
	if misc.Name != "misc" {
		t.Fatalf("expected nested misc section to remain, got %q", misc.Name)
	}
	kv := misc.Body[0].(KeyValue)
	if kv.Key != "vfr" || kv.Value != "1" {
		t.Fatalf("expected nested misc.vfr to remain unchanged, got %+v", kv)
	}
	if report.Translated != 0 {
		t.Fatalf("expected no translated lines, got %+v", report)
	}
}

func TestNormalizeDropsShadowIgnoreWindow(t *testing.T) {
	nodes := []Node{Section{baseNode: baseNode{pos: Position{File: "general.conf", Line: 1}}, Name: "decoration", Body: []Node{
		KeyValue{baseNode: baseNode{pos: Position{File: "general.conf", Line: 2}}, Key: "rounding", Value: "10"},
		Section{baseNode: baseNode{pos: Position{File: "general.conf", Line: 3}}, Name: "shadow", Body: []Node{
			KeyValue{baseNode: baseNode{pos: Position{File: "general.conf", Line: 4}}, Key: "ignore_window", Value: "true"},
		}},
	}}}

	out, report := normalize(nodes)
	decoration := out[0].(Section)
	if len(decoration.Body) != 1 {
		t.Fatalf("expected empty shadow section to be removed, got %+v", decoration.Body)
	}
	kv := decoration.Body[0].(KeyValue)
	if kv.Key != "rounding" || kv.Value != "10" {
		t.Fatalf("expected sibling key to remain, got %+v", kv)
	}
	if report.Flagged != 1 {
		t.Fatalf("expected one flagged line, got %+v", report)
	}
	if len(report.Notes) != 1 {
		t.Fatalf("expected removal note, got %+v", report)
	}
	note := report.Notes[0]
	if note.File != "general.conf" || note.Line != 4 || note.Text != "removed decoration.shadow.ignore_window; Hyprland 0.55 defaults to old enabled behavior" {
		t.Fatalf("unexpected removal note: %+v", note)
	}
}
