// Package vim maps keys to editor actions without depending on a terminal.
package vim

import (
	"math"

	"i/core"
)

type Key int

const (
	Rune Key = iota
	Escape
	Enter
	Backspace
	Tab
	Left
	Down
	Up
	Right
	CtrlR
	CtrlD
	CtrlU
	CtrlF
	CtrlB
)

type Action int

const (
	Ignore Action = iota
	Move
	EnterInsert
	AppendAfter
	AppendEnd
	EnterNormal
	InsertText
	InsertNewline
	DeleteBack
	Operate
	ReplaceRune
	OpenAbove
	OpenBelow
	Indent
	Outdent
	ToggleVisual
	ToggleVisualLine
	PasteAfter
	PasteBefore
	Undo
	Redo
	HalfDown
	HalfUp
	PageDown
	PageUp
	SearchPrompt
	SearchNext
	SearchPrevious
	Command
)

type Input struct {
	Action   Action
	Text     string
	Rune     rune
	Motion   core.Motion
	Operator core.Operator
	Count    int
}

// Parser tracks an unfinished Normal-mode command for one view.
type Parser struct {
	pending  rune
	pendingG bool
	count    int
}

func (p *Parser) Feed(mode core.Mode, key Key, char rune) Input {
	if key == Escape {
		*p = Parser{}
		return Input{Action: EnterNormal}
	}
	if mode == core.Insert {
		switch key {
		case Enter:
			return Input{Action: InsertNewline}
		case Tab:
			return Input{Action: InsertText, Text: "\t"}
		case Backspace:
			return Input{Action: DeleteBack}
		case Rune:
			return Input{Action: InsertText, Text: string(char)}
		}
		if motion, ok := keyMotion(key, 0); ok {
			return Input{Action: Move, Motion: motion, Count: 1}
		}
		return Input{}
	}

	lineNumber := max(1, p.count)
	count := min(9999, lineNumber) // Bound repeated work, not absolute line jumps.
	pending := p.pending
	if pending == 'r' {
		*p = Parser{}
		if key == Tab {
			return Input{Action: ReplaceRune, Rune: '\t', Count: count}
		}
		if key == Rune {
			return Input{Action: ReplaceRune, Rune: char, Count: count}
		}
		return Input{}
	}
	if pending == '<' || pending == '>' {
		*p = Parser{}
		if key == Rune && char == pending {
			return indentInput(char, count)
		}
		return Input{}
	}
	if p.pendingG {
		*p = Parser{}
		if key == Rune && char == 'g' {
			return motionInput(pending, core.ToLineNumber, lineNumber)
		}
		return Input{}
	}
	if key == Rune && char == 'g' {
		p.pendingG = true
		return Input{}
	}
	if key == Rune && char == 'G' {
		motion := core.ToLastLine
		if p.count > 0 {
			motion = core.ToLineNumber
		}
		*p = Parser{}
		return motionInput(pending, motion, lineNumber)
	}
	if pending != 0 {
		*p = Parser{}
		if key == Rune && pending == char {
			return motionInput(pending, core.WholeLine, count)
		}
		if motion, ok := keyMotion(key, char); ok {
			return motionInput(pending, motion, count)
		}
		return Input{}
	}
	if key == Rune && (char >= '1' && char <= '9' || char == '0' && p.count > 0) {
		digit := int(char - '0')
		if p.count > (math.MaxInt-digit)/10 {
			p.count = math.MaxInt
		} else {
			p.count = p.count*10 + digit
		}
		return Input{}
	}
	if key == Rune && (char == '<' || char == '>') {
		switch mode {
		case core.Normal:
			p.pending = char
		case core.VisualLine:
			p.count = 0
			return indentInput(char, 1)
		default:
			p.count = 0
		}
		return Input{}
	}
	visual := mode == core.Visual || mode == core.VisualLine
	if key == Rune && (char == 'd' || char == 'c' || char == 'y' || char == 'r' && !visual) {
		if visual {
			p.count = 0
			return Input{Action: Operate, Operator: operator(char), Count: count}
		}
		p.pending = char
		return Input{}
	}
	p.count = 0
	if key == Rune {
		switch char {
		case 'J':
			return Input{Action: Move, Motion: core.ToDown, Count: count * 5}
		case 'K':
			return Input{Action: Move, Motion: core.ToUp, Count: count * 5}
		}
	}
	if motion, ok := keyMotion(key, char); ok {
		return Input{Action: Move, Motion: motion, Count: count}
	}
	if key == Rune && char == 'v' {
		return Input{Action: ToggleVisual}
	}
	if key == Rune && char == 'V' {
		return Input{Action: ToggleVisualLine}
	}
	switch key {
	case CtrlD:
		return Input{Action: HalfDown, Count: count}
	case CtrlU:
		return Input{Action: HalfUp, Count: count}
	case CtrlF:
		return Input{Action: PageDown, Count: count}
	case CtrlB:
		return Input{Action: PageUp, Count: count}
	case Rune:
		switch char {
		case '/', '?':
			return Input{Action: SearchPrompt, Rune: char, Count: count}
		case 'n':
			return Input{Action: SearchNext, Count: count}
		case 'N':
			return Input{Action: SearchPrevious, Count: count}
		}
	}
	if visual {
		return Input{}
	}
	if key == CtrlR {
		return Input{Action: Redo, Count: count}
	}
	if key == Rune {
		switch char {
		case 'i':
			return Input{Action: EnterInsert}
		case 'a':
			return Input{Action: AppendAfter}
		case 'A':
			return Input{Action: AppendEnd}
		case 'x':
			return motionInput('d', core.ToRight, count)
		case 'o':
			return Input{Action: OpenBelow}
		case 'O':
			return Input{Action: OpenAbove}
		case 'p':
			return Input{Action: PasteAfter, Count: count}
		case 'P':
			return Input{Action: PasteBefore, Count: count}
		case 'u':
			return Input{Action: Undo, Count: count}
		case ':':
			return Input{Action: Command}
		}
	}
	return Input{}
}

func indentInput(char rune, count int) Input {
	if char == '<' {
		return Input{Action: Outdent, Count: count}
	}
	return Input{Action: Indent, Count: count}
}

func motionInput(pending rune, motion core.Motion, count int) Input {
	if pending != 0 {
		return Input{Action: Operate, Operator: operator(pending), Motion: motion, Count: count}
	}
	return Input{Action: Move, Motion: motion, Count: count}
}

func operator(char rune) core.Operator {
	switch char {
	case 'c':
		return core.Change
	case 'y':
		return core.Yank
	default:
		return core.Delete
	}
}

func keyMotion(key Key, char rune) (core.Motion, bool) {
	switch key {
	case Left:
		return core.ToLeft, true
	case Down:
		return core.ToDown, true
	case Up:
		return core.ToUp, true
	case Right:
		return core.ToRight, true
	case Rune:
		switch char {
		case 'h':
			return core.ToLeft, true
		case 'j':
			return core.ToDown, true
		case 'k':
			return core.ToUp, true
		case 'l':
			return core.ToRight, true
		case '0':
			return core.ToLineStart, true
		case '$':
			return core.ToLineEnd, true
		case 'w':
			return core.WordStart, true
		case 'e':
			return core.WordEnd, true
		case 'W':
			return core.BigWordStart, true
		case 'E':
			return core.BigWordEnd, true
		case 'b':
			return core.PrevWordStart, true
		case 'B':
			return core.PrevBigWordStart, true
		}
	}
	return 0, false
}
