// Package vim maps keys to editor actions without depending on a terminal.
package vim

import (
	"math"
	"strconv"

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
	CtrlW
	CtrlK
	Home
	End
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
	DeleteWordBack
	DeleteToLineEnd
	Operate
	OperateTextObject
	SelectTextObject
	ReplaceRune
	OpenAbove
	OpenBelow
	Indent
	Outdent
	ToggleVisual
	ToggleVisualLine
	ToggleWrap
	CenterRow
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
	EnterInsertAtFirstNonblank
)

type Input struct {
	Action     Action
	Text       string
	Rune       rune
	Motion     core.Motion
	Operator   core.Operator
	TextObject core.TextObject
	Count      int
}

type commandPhase uint8

const (
	ready commandPhase = iota
	awaitOperatorMotion
	awaitTextObject
	awaitMotionSuffix
	awaitReplacement
	awaitIndentRepeat
	awaitViewCommand
	awaitViewOption
	awaitCenterRow
)

type operatorBinding struct {
	key rune
	op  core.Operator
}

// Parser tracks an unfinished Vim command for one view.
type Parser struct {
	phase     commandPhase
	count     int
	operator  operatorBinding
	objectKey rune
	indentKey rune
}

// Pending returns the unfinished command prefix, or an empty string when ready.
func (p *Parser) Pending() string {
	var prefix string
	if p.count > 0 {
		prefix = strconv.Itoa(p.count)
	}
	if p.operator.key != 0 {
		prefix += string(p.operator.key)
	}
	switch p.phase {
	case awaitTextObject:
		prefix += string(p.objectKey)
	case awaitMotionSuffix:
		prefix += "g"
	case awaitReplacement:
		prefix += "r"
	case awaitIndentRepeat:
		prefix += string(p.indentKey)
	case awaitViewCommand:
		prefix += ","
	case awaitViewOption:
		prefix += ",v"
	case awaitCenterRow:
		prefix += "z"
	}
	return prefix
}

func (p *Parser) Feed(mode core.Mode, key Key, char rune) Input {
	if key == Escape {
		*p = Parser{}
		return Input{Action: EnterNormal}
	}
	if mode == core.Insert {
		return insertBinding(key, char)
	}
	input, waiting := p.feedCommand(mode, key, char)
	if !waiting {
		*p = Parser{}
	}
	return input
}

func insertBinding(key Key, char rune) Input {
	switch key {
	case Enter:
		return Input{Action: InsertNewline}
	case Tab:
		return Input{Action: InsertText, Text: "\t"}
	case Backspace:
		return Input{Action: DeleteBack}
	case CtrlW:
		return Input{Action: DeleteWordBack}
	case CtrlK:
		return Input{Action: DeleteToLineEnd}
	case Rune:
		return Input{Action: InsertText, Text: string(char)}
	}
	if input := lineBoundaryBinding(key); input.Action != Ignore {
		return input
	}
	if motion, ok := keyMotion(key, 0); ok {
		return Input{Action: Move, Motion: motion, Count: 1}
	}
	return Input{}
}

// feedCommand reports whether the parser needs another key. Both completed
// commands and invalid sequences leave the parser ready for a fresh command.
func (p *Parser) feedCommand(mode core.Mode, key Key, char rune) (Input, bool) {
	lineNumber := max(1, p.count)
	count := min(9999, lineNumber) // Bound repeated work, not absolute line jumps.
	switch p.phase {
	case awaitCenterRow:
		if key == Rune && char == 'z' {
			return Input{Action: CenterRow}, false
		}
		return Input{}, false
	case awaitViewCommand:
		if key == Rune && char == 'v' {
			p.phase = awaitViewOption
			return Input{}, true
		}
		return Input{}, false
	case awaitViewOption:
		if key == Rune && char == 'w' {
			return Input{Action: ToggleWrap}, false
		}
		return Input{}, false
	case awaitReplacement:
		if key == Tab {
			return Input{Action: ReplaceRune, Rune: '\t', Count: count}, false
		}
		if key == Rune {
			return Input{Action: ReplaceRune, Rune: char, Count: count}, false
		}
		return Input{}, false
	case awaitIndentRepeat:
		if key == Rune && char == p.indentKey {
			return indentInput(char, count), false
		}
		return Input{}, false
	case awaitTextObject:
		object := core.TextObject{Delimiter: char, Around: p.objectKey == 'a'}
		if key == Rune && object.Valid() {
			if p.operator.key == 0 {
				return Input{Action: SelectTextObject, TextObject: object, Count: count}, false
			}
			return Input{Action: OperateTextObject, Operator: p.operator.op, TextObject: object, Count: count}, false
		}
		return Input{}, false
	case awaitMotionSuffix:
		if key == Rune && char == 'g' {
			return p.motionInput(core.ToLineNumber, lineNumber), false
		}
		return Input{}, false
	}

	// gg and G are valid both on their own and after an operator.
	if key == Rune {
		switch char {
		case 'g':
			p.phase = awaitMotionSuffix
			return Input{}, true
		case 'G':
			if p.count > 0 {
				return p.motionInput(core.ToLineNumber, lineNumber), false
			}
			return p.motionInput(core.ToLastLine, 1), false
		}
	}
	if p.phase == awaitOperatorMotion {
		if key == Rune && (char == 'i' || char == 'a') {
			p.phase, p.objectKey = awaitTextObject, char
			return Input{}, true
		}
		if key == Rune && char == p.operator.key {
			return p.motionInput(core.WholeLine, count), false
		}
		if motion, ok := keyMotion(key, char); ok {
			return p.motionInput(motion, count), false
		}
		return Input{}, false
	}
	return p.feedFresh(mode, key, char, count)
}

func (p *Parser) feedFresh(mode core.Mode, key Key, char rune, count int) (Input, bool) {
	if key == Rune {
		if p.takeCount(char) {
			return Input{}, true
		}
		visual := mode == core.Visual || mode == core.VisualLine
		if op, ok := operatorFor(char); ok {
			if visual {
				return Input{Action: Operate, Operator: op, Count: count}, false
			}
			p.phase = awaitOperatorMotion
			p.operator = operatorBinding{key: char, op: op}
			return Input{}, true
		}
		switch char {
		case 'i', 'a':
			if visual {
				p.phase, p.objectKey = awaitTextObject, char
				return Input{}, true
			}
		case 'z':
			if mode == core.Normal && p.count == 0 {
				p.phase = awaitCenterRow
				return Input{}, true
			}
		case ',':
			if mode == core.Normal && p.count == 0 {
				p.phase = awaitViewCommand
				return Input{}, true
			}
		case 'r':
			if !visual {
				p.phase = awaitReplacement
				return Input{}, true
			}
		case '<', '>':
			switch mode {
			case core.Normal:
				p.phase = awaitIndentRepeat
				p.indentKey = char
				return Input{}, true
			case core.VisualLine:
				return indentInput(char, 1), false
			}
		}
	}
	return commandBinding(mode, key, char, count), false
}

func (p *Parser) takeCount(char rune) bool {
	if char < '0' || char > '9' || char == '0' && p.count == 0 {
		return false
	}
	digit := int(char - '0')
	if p.count > (math.MaxInt-digit)/10 {
		p.count = math.MaxInt
	} else {
		p.count = p.count*10 + digit
	}
	return true
}

func commandBinding(mode core.Mode, key Key, char rune, count int) Input {
	if input := lineBoundaryBinding(key); input.Action != Ignore {
		return input
	}
	// These jumps are standalone commands, not operator motions.
	if key == Rune {
		switch char {
		case 'J':
			return Input{Action: Move, Motion: core.ToDown, Count: count * 5}
		case 'K':
			return Input{Action: Move, Motion: core.ToUp, Count: count * 5}
		case '%':
			return Input{Action: Move, Motion: core.ToMatchingBracket, Count: 1}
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
		case '/', '?', 'f', 'F':
			return Input{Action: SearchPrompt, Rune: char, Count: count}
		case 'n':
			return Input{Action: SearchNext, Count: count}
		case 'N':
			return Input{Action: SearchPrevious, Count: count}
		}
	}
	if mode == core.Visual || mode == core.VisualLine {
		return Input{}
	}
	if key == CtrlR {
		return Input{Action: Redo, Count: count}
	}
	if key == Rune {
		switch char {
		case 'i':
			return Input{Action: EnterInsert}
		case 'I':
			return Input{Action: EnterInsertAtFirstNonblank}
		case 'a':
			return Input{Action: AppendAfter}
		case 'A':
			return Input{Action: AppendEnd}
		case 'x':
			return Input{Action: Operate, Operator: core.Delete, Motion: core.ToRight, Count: count}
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

func (p *Parser) motionInput(motion core.Motion, count int) Input {
	if p.operator.key != 0 {
		return Input{Action: Operate, Operator: p.operator.op, Motion: motion, Count: count}
	}
	return Input{Action: Move, Motion: motion, Count: count}
}

func operatorFor(char rune) (core.Operator, bool) {
	switch char {
	case 'd':
		return core.Delete, true
	case 'c':
		return core.Change, true
	case 'y':
		return core.Yank, true
	default:
		return 0, false
	}
}

// Home and End are standalone moves on the current line, even with a count.
func lineBoundaryBinding(key Key) Input {
	switch key {
	case Home:
		return Input{Action: Move, Motion: core.ToLineStart, Count: 1}
	case End:
		return Input{Action: Move, Motion: core.ToLineEnd, Count: 1}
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
		case '_':
			return core.ToFirstNonblank, true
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
