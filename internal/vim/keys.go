// Package vim maps keys to editor actions without depending on a terminal.
package vim

import "i/core"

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
)

type Action int

const (
	Ignore Action = iota
	Move
	EnterInsert
	EnterNormal
	InsertText
	DeleteBack
	Operate
	ReplaceRune
	OpenAbove
	OpenBelow
	Undo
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
	pending rune
	count   int
}

func (p *Parser) Feed(mode core.Mode, key Key, char rune) Input {
	if key == Escape {
		*p = Parser{}
		return Input{Action: EnterNormal}
	}
	if mode == core.Insert {
		switch key {
		case Enter:
			return Input{Action: InsertText, Text: "\n"}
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

	count := max(1, p.count)
	if pending := p.pending; pending != 0 {
		*p = Parser{}
		if pending == 'r' {
			if key == Tab {
				return Input{Action: ReplaceRune, Rune: '\t', Count: count}
			}
			if key == Rune {
				return Input{Action: ReplaceRune, Rune: char, Count: count}
			}
			return Input{}
		}
		op := core.Delete
		if pending == 'c' {
			op = core.Change
		}
		if key == Rune && pending == char {
			return Input{Action: Operate, Operator: op, Motion: core.WholeLine, Count: count}
		}
		if motion, ok := keyMotion(key, char); ok {
			return Input{Action: Operate, Operator: op, Motion: motion, Count: count}
		}
		return Input{}
	}
	if key == Rune && (char >= '1' && char <= '9' || char == '0' && p.count > 0) {
		p.count = min(9999, p.count*10+int(char-'0'))
		return Input{}
	}
	if key == Rune && (char == 'd' || char == 'c' || char == 'r') {
		p.pending = char
		return Input{}
	}
	p.count = 0
	if motion, ok := keyMotion(key, char); ok {
		return Input{Action: Move, Motion: motion, Count: count}
	}
	if key == Rune {
		switch char {
		case 'i':
			return Input{Action: EnterInsert}
		case 'o':
			return Input{Action: OpenBelow}
		case 'O':
			return Input{Action: OpenAbove}
		case 'u':
			return Input{Action: Undo, Count: count}
		case ':':
			return Input{Action: Command}
		}
	}
	return Input{}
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
		}
	}
	return 0, false
}
