package converter

type Position struct {
	File string
	Line int
}

type Node interface {
	Position() Position
}

type baseNode struct {
	pos Position
	raw string
}

func (n baseNode) Position() Position {
	return n.pos
}

func (n baseNode) Raw() string {
	return n.raw
}

type Comment struct {
	baseNode
	Text string
}

type Blank struct {
	baseNode
}

type KeyValue struct {
	baseNode
	Section []string
	Key     string
	Value   string
	Comment string
}

type Variable struct {
	baseNode
	Name  string
	Value string
}

type Section struct {
	baseNode
	Name string
	Body []Node
	End  string
}

type Directive struct {
	baseNode
	Name    string
	Value   string
	Comment string
}
