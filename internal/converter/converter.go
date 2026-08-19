package converter

// ConversionInput is one source file to convert.
type ConversionInput struct {
	File       string
	ConfigRoot string
	Source     string
}

// Convert is the pure conversion entry point.
func Convert(input ConversionInput) (string, Report, error) {
	if input.Source == "" {
		return "", Report{}, nil
	}
	nodes, err := parse(input.File, input.Source)
	if err != nil {
		return "", Report{}, err
	}
	normalized, normalizeReport := normalize(nodes)
	lua, generateReport := generate(normalized, input.ConfigRoot)
	generateReport.Translated += normalizeReport.Translated
	generateReport.Flagged += normalizeReport.Flagged
	generateReport.Notes = append(normalizeReport.Notes, generateReport.Notes...)
	return lua, generateReport, nil
}
