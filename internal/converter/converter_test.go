package converter

import "testing"

func TestConvertEmptySource(t *testing.T) {
	lua, report, err := Convert(ConversionInput{File: "empty.conf", Source: ""})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	if lua != "" {
		t.Fatalf("expected empty Lua output, got %q", lua)
	}
	if report.Translated != 0 || report.Flagged != 0 || len(report.Notes) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestReportAddTranslatedAccumulatesCount(t *testing.T) {
	report := Report{}

	report.AddTranslated(2)
	report.AddTranslated(3)

	if report.Translated != 5 {
		t.Fatalf("expected translated count 5, got %d", report.Translated)
	}
}

func TestReportAddFlagAppendsNoteAndPreservesFields(t *testing.T) {
	report := Report{}

	report.AddFlag("config.conf", 12, "unsupported directive")

	if report.Flagged != 1 {
		t.Fatalf("expected flagged count 1, got %d", report.Flagged)
	}
	if len(report.Notes) != 1 {
		t.Fatalf("expected 1 note, got %d", len(report.Notes))
	}

	note := report.Notes[0]
	if note.File != "config.conf" || note.Line != 12 || note.Text != "unsupported directive" {
		t.Fatalf("unexpected note: %+v", note)
	}
}

func TestCommentPositionReturnsEmbeddedBaseNodePosition(t *testing.T) {
	node := Comment{baseNode: baseNode{pos: Position{File: "config.conf", Line: 7}}, Text: "note"}

	pos := node.Position()

	if pos.File != "config.conf" || pos.Line != 7 {
		t.Fatalf("unexpected position: %+v", pos)
	}
}
