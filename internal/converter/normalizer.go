package converter

func normalize(nodes []Node) ([]Node, Report) {
	var report Report
	normalized, _ := normalizeNodes(nil, nodes, &report)
	return normalized, report
}

func normalizeNodes(path []string, nodes []Node, report *Report) ([]Node, bool) {
	out := make([]Node, 0, len(nodes))
	removedShadowIgnoreWindow := false
	for _, node := range nodes {
		switch n := node.(type) {
		case Section:
			childPath := append(append([]string{}, path...), n.Name)
			body, removed := normalizeNodes(childPath, n.Body, report)
			n.Body = body
			if removed {
				removedShadowIgnoreWindow = true
			}
			if removed && sectionWasClearedByNormalization(childPath) && hasOnlyCommentsOrBlanks(n.Body) {
				continue
			}
			if len(path) == 0 && n.Name == "misc" {
				kept := make([]Node, 0, len(n.Body))
				var debugBody []Node
				for _, child := range n.Body {
					kv, ok := child.(KeyValue)
					if ok && kv.Key == "vfr" {
						moved := kv
						moved.Value = boolish(kv.Value)
						debugBody = append(debugBody, moved)
						report.AddTranslated(1)
						continue
					}
					kept = append(kept, child)
				}
				if len(kept) > 0 {
					n.Body = kept
					out = append(out, n)
				}
				if len(debugBody) > 0 {
					out = append(out, Section{baseNode: n.baseNode, Name: "debug", Body: debugBody})
				}
				continue
			}
			out = append(out, n)
		case KeyValue:
			if len(path) == 2 && path[0] == "decoration" && path[1] == "shadow" && n.Key == "ignore_window" {
				report.AddFlag(n.Position().File, n.Position().Line, "removed decoration.shadow.ignore_window; Hyprland 0.55 defaults to old enabled behavior")
				removedShadowIgnoreWindow = true
				continue
			}
			out = append(out, n)
		default:
			out = append(out, n)
		}
	}
	return out, removedShadowIgnoreWindow
}

func sectionWasClearedByNormalization(path []string) bool {
	return len(path) == 2 && path[0] == "decoration" && path[1] == "shadow"
}

func hasOnlyCommentsOrBlanks(nodes []Node) bool {
	for _, node := range nodes {
		switch node.(type) {
		case Comment, Blank:
		default:
			return false
		}
	}
	return true
}

func boolish(value string) string {
	switch value {
	case "1", "true", "yes", "on":
		return "true"
	default:
		return value
	}
}
