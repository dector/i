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
	MoveWordStart
	MoveWordEnd
	MoveBigWordStart
	MoveBigWordEnd
	EnterInsert
	EnterNormal
	InsertText
	DeleteBack
	Undo
	Command
)

func Interpret(mode core.Mode, key Key, char rune) (Action, string) {
	switch key {
	case Left:
		return MoveLeft, ""
	case Down:
		return MoveDown, ""
	case Up:
		return MoveUp, ""
	case Right:
		return MoveRight, ""
	}
	if mode == core.Insert {
		switch key {
		case Escape:
			return EnterNormal, ""
		case Enter:
			return InsertText, "\n"
		case Tab:
			return InsertText, "\t"
		case Backspace:
			return DeleteBack, ""
		case Rune:
			return InsertText, string(char)
		}
	} else if key == Rune {
		switch char {
		case 'h':
			return MoveLeft, ""
		case 'j':
			return MoveDown, ""
		case 'k':
			return MoveUp, ""
		case 'l':
			return MoveRight, ""
		case 'w':
			return MoveWordStart, ""
		case 'e':
			return MoveWordEnd, ""
		case 'W':
			return MoveBigWordStart, ""
		case 'E':
			return MoveBigWordEnd, ""
		case 'i':
			return EnterInsert, ""
		case 'u':
			return Undo, ""
		case ':':
			return Command, ""
		}
	}
	return Ignore, ""
}
