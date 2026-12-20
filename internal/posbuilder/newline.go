package posbuilder

// NewLines wraps a slice of ints, each int is the beginning position of a line.
type NewLines struct {
	data []int
	buf  [64]int
}

func NewNewLines() NewLines {
	return NewLines{data: make([]int, 0, 128)}
}

// Init backs data with the embedded fixed buffer so small files do not allocate.
func (nl *NewLines) Init() {
	nl.data = nl.buf[:0]
}

// Reset clears recorded line starts while preserving reasonable capacity.
func (nl *NewLines) Reset() {
	if cap(nl.data) == 0 || cap(nl.data) > 4096 {
		nl.data = nl.buf[:0]
		return
	}
	nl.data = nl.data[:0]
}

func (nl *NewLines) Append(p int) {
	if len(nl.data) == 0 || nl.data[len(nl.data)-1] < p {
		nl.data = append(nl.data, p)
	}
}

// LastLineIfAfter returns the current last line and its start offset when p
// lies on or after the last recorded line start.
func (nl *NewLines) LastLineIfAfter(p int) (line int, lineStart int, ok bool) {
	n := len(nl.data)
	if n == 0 {
		return 1, 0, true
	}
	last := nl.data[n-1]
	if p >= last {
		return n + 1, last, true
	}
	return 0, 0, false
}

// GetLine returns the line number, and beginning of the line.
func (nl *NewLines) GetLine(p int) (line int, lineStart int) {
	line = len(nl.data) + 1
	lineStart = 0
	if len(nl.data) > 0 {
		lineStart = nl.data[len(nl.data)-1]
	}

	for i := len(nl.data) - 1; i >= 0; i-- {
		if p < nl.data[i] {
			line = i + 1

			if i-1 >= 0 {
				lineStart = nl.data[i-1]
			} else {
				lineStart = 0
			}
		} else {
			break
		}
	}

	return line, lineStart
}
