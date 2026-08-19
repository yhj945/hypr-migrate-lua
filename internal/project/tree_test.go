package project

import "testing"

func TestLuaOutputPath(t *testing.T) {
	got := LuaOutputPath("/home/example/.config/hypr", "/tmp/out", "/home/example/.config/hypr/conf.d/general.conf")
	want := "/tmp/out/conf.d/general.lua"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestLuaOutputPathOutsideRootUsesBasename(t *testing.T) {
	got := LuaOutputPath("/home/example/.config/hypr", "/tmp/out", "/home/example/other.conf")
	want := "/tmp/out/other.lua"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
