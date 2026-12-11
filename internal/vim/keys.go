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
	MoveLeft
	MoveDown
	MoveUp
	MoveRight
	MoveWord
	EnterInsert
	EnterNormal
	InsertText
	DeleteBack
	DeleteWord
	DeleteLine
	ChangeWord
	ChangeLine
	Undo
	Command
)

type Input struct {
	Action Action
	Text   string
	Motion core.WordMotion
}

// Parser tracks an unfinished Normal-mode command for one view.
type Parser struct {
	pending rune
}

func (p *Parser) Feed(mode core.Mode, key Key, char rune) Input {
	if pending := p.pending; pending != 0 {
		p.pending = 0
		if mode == core.Normal && key == Rune {
			word, line := DeleteWord, DeleteLine
			if pending == 'c' {
				word, line = ChangeWord, ChangeLine
			}
			if char == pending {
				return Input{Action: line}
			}
			if motion, ok := wordMotion(char); ok {
				return Input{Action: word, Motion: motion}
			}
		}
		return Input{}
	}
	switch key {
	case Left:
		return Input{Action: MoveLeft}
	case Down:
		return Input{Action: MoveDown}
	case Up:
		return Input{Action: MoveUp}
	case Right:
		return Input{Action: MoveRight}
	}
	if mode == core.Insert {
		switch key {
		case Escape:
			return Input{Action: EnterNormal}
		case Enter:
			return Input{Action: InsertText, Text: "\n"}
		case Tab:
			return Input{Action: InsertText, Text: "\t"}
		case Backspace:
			return Input{Action: DeleteBack}
		case Rune:
			return Input{Action: InsertText, Text: string(char)}
		}
	} else if key == Rune {
		switch char {
		case 'h':
			return Input{Action: MoveLeft}
		case 'j':
			return Input{Action: MoveDown}
		case 'k':
			return Input{Action: MoveUp}
		case 'l':
			return Input{Action: MoveRight}
		case 'd', 'c':
			p.pending = char
		case 'i':
			return Input{Action: EnterInsert}
		case 'u':
			return Input{Action: Undo}
		case ':':
			return Input{Action: Command}
		default:
			if motion, ok := wordMotion(char); ok {
				return Input{Action: MoveWord, Motion: motion}
			}
		}
	}
	return Input{}
}

func wordMotion(char rune) (core.WordMotion, bool) {
	switch char {
	case 'w':
		return core.WordStart, true
	case 'e':
		return core.WordEnd, true
	case 'W':
		return core.BigWordStart, true
	case 'E':
		return core.BigWordEnd, true
	default:
		return 0, false
	}
}
