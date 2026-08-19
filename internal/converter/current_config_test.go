package converter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCurrentHyprFixtureDoesNotCrash(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "current-hypr")
	files := []string{
		"hyprland.conf",
		"conf.d/general.conf",
		"conf.d/env.conf",
		"conf.d/colors.conf",
		"conf.d/execs.conf",
		"conf.d/keybinds.conf",
		"conf.d/rules.conf",
		"custom/general.conf",
		"custom/env.conf",
		"custom/execs.conf",
		"custom/rules.conf",
		"custom/keybinds.conf",
	}
	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			path := filepath.Join(root, file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			_, _, err = Convert(ConversionInput{File: file, Source: string(data)})
			if err != nil {
				t.Fatalf("Convert returned error: %v", err)
			}
		})
	}
}
