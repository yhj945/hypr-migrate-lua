package converter

type Report struct {
	Translated int
	Flagged    int
	Notes      []Note
}

type Note struct {
	File string
	Line int
	Text string
}

func (r *Report) AddTranslated(count int) {
	r.Translated += count
}

func (r *Report) AddFlag(file string, line int, text string) {
	r.Flagged++
	r.Notes = append(r.Notes, Note{File: file, Line: line, Text: text})
}
