package ui

// lineEditor is a minimal single-line editor with history navigation. It is
// kept separate from the Bubble Tea model so it can be unit tested.
type lineEditor struct {
	buf     []rune
	cursor  int
	histPos int    // index into history while browsing; len(history) = not browsing
	draft   string // what was typed before browsing history
}

func (e *lineEditor) String() string { return string(e.buf) }

func (e *lineEditor) Set(s string) {
	e.buf = []rune(s)
	e.cursor = len(e.buf)
}

func (e *lineEditor) Reset(historyLen int) {
	e.Set("")
	e.histPos = historyLen
	e.draft = ""
}

func (e *lineEditor) Insert(s string) {
	r := []rune(s)
	e.buf = append(e.buf[:e.cursor], append(r, e.buf[e.cursor:]...)...)
	e.cursor += len(r)
}

func (e *lineEditor) Backspace() {
	if e.cursor == 0 {
		return
	}
	e.buf = append(e.buf[:e.cursor-1], e.buf[e.cursor:]...)
	e.cursor--
}

func (e *lineEditor) Delete() {
	if e.cursor < len(e.buf) {
		e.buf = append(e.buf[:e.cursor], e.buf[e.cursor+1:]...)
	}
}

func (e *lineEditor) Left()  { e.cursor = max(0, e.cursor-1) }
func (e *lineEditor) Right() { e.cursor = min(len(e.buf), e.cursor+1) }
func (e *lineEditor) Home()  { e.cursor = 0 }
func (e *lineEditor) End()   { e.cursor = len(e.buf) }

// KillLine clears everything before the cursor (ctrl+u).
func (e *lineEditor) KillLine() {
	e.buf = e.buf[e.cursor:]
	e.cursor = 0
}

// HistoryPrev and HistoryNext browse history like a shell.
func (e *lineEditor) HistoryPrev(h []string) {
	if e.histPos > len(h) {
		e.histPos = len(h)
	}
	if e.histPos == len(h) {
		e.draft = e.String()
	}
	if e.histPos > 0 {
		e.histPos--
		e.Set(h[e.histPos])
	}
}

func (e *lineEditor) HistoryNext(h []string) {
	if e.histPos >= len(h) {
		return
	}
	e.histPos++
	if e.histPos == len(h) {
		e.Set(e.draft)
	} else {
		e.Set(h[e.histPos])
	}
}
