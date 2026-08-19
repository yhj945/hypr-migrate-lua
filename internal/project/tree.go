package project

import (
	"path/filepath"
	"strings"
)

func LuaOutputPath(root string, outRoot string, sourcePath string) string {
	rel, err := filepath.Rel(root, sourcePath)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		rel = filepath.Base(sourcePath)
	}
	withoutExt := strings.TrimSuffix(rel, filepath.Ext(rel))
	return filepath.Join(outRoot, withoutExt+".lua")
}
