package converter

import "testing"

func TestParseSectionKeyValue(t *testing.T) {
	nodes, err := parse("general.conf", "general {\n    gaps_in = 4\n}\n")
	if err != nil {
		t.Fatalf("parse returned error: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}
	section, ok := nodes[0].(Section)
	if !ok {
		t.Fatalf("expected Section, got %T", nodes[0])
	}
	if section.Name != "general" || len(section.Body) != 1 {
		t.Fatalf("unexpected section: %+v", section)
	}
	kv, ok := section.Body[0].(KeyValue)
	if !ok {
		t.Fatalf("expected KeyValue, got %T", section.Body[0])
	}
	if kv.Key != "gaps_in" || kv.Value != "4" {
		t.Fatalf("unexpected key/value: %+v", kv)
	}
}

func TestParseDirective(t *testing.T) {
	nodes, err := parse("hyprland.conf", "source=~/.config/hypr/conf.d/general.conf\n")
	if err != nil {
		t.Fatalf("parse returned error: %v", err)
	}
	directive, ok := nodes[0].(Directive)
	if !ok {
		t.Fatalf("expected Directive, got %T", nodes[0])
	}
	if directive.Name != "source" || directive.Value != "~/.config/hypr/conf.d/general.conf" {
		t.Fatalf("unexpected directive: %+v", directive)
	}
}

func TestParseCommentPreservesHash(t *testing.T) {
	nodes, err := parse("hyprland.conf", "# hello\n")
	if err != nil {
		t.Fatalf("parse returned error: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}
	comment, ok := nodes[0].(Comment)
	if !ok {
		t.Fatalf("expected Comment, got %T", nodes[0])
	}
	if comment.Text != "# hello" {
		t.Fatalf("expected comment text %q, got %q", "# hello", comment.Text)
	}
}

func TestParseSectionWithInlineComment(t *testing.T) {
	nodes, err := parse("hyprlock.conf", "label { # Clock\n    text = $TIME\n} # end label\n")
	if err != nil {
		t.Fatalf("parse returned error: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}
	section, ok := nodes[0].(Section)
	if !ok {
		t.Fatalf("expected Section, got %T", nodes[0])
	}
	if section.Name != "label" || len(section.Body) != 1 {
		t.Fatalf("unexpected section: %+v", section)
	}
}

func TestParseInlineCommentPreservesQuotedHash(t *testing.T) {
	nodes, err := parse("execs.conf", "exec = sh -c 'echo # ok' # launch\n")
	if err != nil {
		t.Fatalf("parse returned error: %v", err)
	}
	directive, ok := nodes[0].(Directive)
	if !ok {
		t.Fatalf("expected Directive, got %T", nodes[0])
	}
	if directive.Value != "sh -c 'echo # ok'" {
		t.Fatalf("unexpected directive value: %+v", directive)
	}
}
