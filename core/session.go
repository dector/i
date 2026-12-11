package core

import (
	"errors"
	"strings"
	"sync"
)

var (
	// ErrUnknownBuffer means the buffer ID does not exist in this session.
	ErrUnknownBuffer = errors.New("unknown buffer")
	// ErrStaleRevision means the buffer changed since the caller read it.
	ErrStaleRevision = errors.New("stale buffer revision")
	// ErrNothingToUndo means the buffer has no undo history.
	ErrNothingToUndo = errors.New("nothing to undo")
)

// BufferID identifies a buffer within a session.
type BufferID uint64

// Revision is a per-buffer version that increases on every text change,
// including undo.
type Revision uint64

// BufferInfo describes a buffer at a single revision.
type BufferInfo struct {
	LineCount int
	Revision  Revision
}

// Session owns a set of buffers and serializes edits across them. Its zero
// value is ready to use. It is safe for concurrent use but must not be copied.
type Session struct {
	mu      sync.RWMutex
	nextID  BufferID
	buffers map[BufferID]*sessionBuffer
}

type sessionBuffer struct {
	text     *Buffer
	revision Revision
	// state identifies the current text across undo; revision never goes back.
	state Revision
	undo  []replacement
	file  *bufferFile
}

type replacement struct {
	start, end Position
	text       string
	priorState Revision
	group      Revision
}

// A change group joins only consecutive edits from the view that started it.
// A different edit to the buffer breaks the group.
type changeGroup struct {
	id, lastRevision Revision
}

// AddBuffer creates a buffer from UTF-8 text with logical LF line breaks.
// A new buffer starts at revision 1 with an empty undo history.
func (s *Session) AddBuffer(text string) (BufferID, error) {
	buf, err := NewBuffer(text)
	if err != nil {
		return 0, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addBuffer(buf, nil), nil
}

// The caller must hold s.mu for writing.
func (s *Session) addBuffer(buf *Buffer, file *bufferFile) BufferID {
	if s.buffers == nil {
		s.buffers = make(map[BufferID]*sessionBuffer)
	}
	s.nextID++
	s.buffers[s.nextID] = &sessionBuffer{text: buf, revision: 1, state: 1, file: file}
	return s.nextID
}

// BufferInfo returns the buffer's current line count and revision.
func (s *Session) BufferInfo(id BufferID) (BufferInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[id]
	if b == nil {
		return BufferInfo{}, ErrUnknownBuffer
	}
	return BufferInfo{LineCount: b.text.LineCount(), Revision: b.revision}, nil
}

// ReadLines returns the lines in [start, end) and the revision they came from.
func (s *Session) ReadLines(id BufferID, start, end int) ([]string, Revision, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b := s.buffers[id]
	if b == nil {
		return nil, 0, ErrUnknownBuffer
	}
	lines, err := b.text.ReadLines(start, end)
	if err != nil {
		return nil, 0, err
	}
	return lines, b.revision, nil
}

// Replace replaces [start, end) if expected matches the buffer's current
// revision. It returns the resulting revision. A no-op keeps the revision
// unchanged and does not add an undo entry.
func (s *Session) Replace(id BufferID, expected Revision, start, end Position, text string) (Revision, error) {
	return s.replace(id, expected, start, end, text, nil)
}

func (s *Session) replace(id BufferID, expected Revision, start, end Position, text string, group *changeGroup) (Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.bufferAtRevision(id, expected)
	if err != nil {
		return 0, err
	}
	if !b.text.validRange(start, end) {
		return 0, ErrInvalidRange
	}
	removed := b.text.rangeText(start, end)
	if removed == text {
		return b.revision, nil
	}
	if err := b.text.Replace(start, end, text); err != nil {
		return 0, err
	}
	inverse := replacement{start: start, end: endOfText(start, text), text: removed, priorState: b.state}
	if group != nil {
		if group.lastRevision != b.revision {
			group.id = b.revision + 1
		}
		group.lastRevision = b.revision + 1
		inverse.group = group.id
	}
	b.undo = append(b.undo, inverse)
	b.revision++
	b.state = b.revision
	return b.revision, nil
}

// Undo reverses the latest edit to the buffer if expected matches its current
// revision. Undo itself advances the revision so old edits stay stale.
func (s *Session) Undo(id BufferID, expected Revision) (Revision, error) {
	revision, _, err := s.undo(id, expected)
	return revision, err
}

func (s *Session) undo(id BufferID, expected Revision) (Revision, Position, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.bufferAtRevision(id, expected)
	if err != nil {
		return 0, Position{}, err
	}
	if len(b.undo) == 0 {
		return 0, Position{}, ErrNothingToUndo
	}
	last := len(b.undo) - 1
	first := last
	if group := b.undo[last].group; group != 0 {
		for first > 0 && b.undo[first-1].group == group {
			first--
		}
	}
	for i := last; i >= first; i-- {
		edit := b.undo[i]
		if err := b.text.Replace(edit.start, edit.end, edit.text); err != nil {
			return 0, Position{}, err
		}
	}
	start := b.undo[first].start
	b.state = b.undo[first].priorState
	clear(b.undo[first:])
	b.undo = b.undo[:first]
	b.revision++
	return b.revision, start, nil
}

// The caller must hold s.mu while using the returned buffer.
func (s *Session) bufferAtRevision(id BufferID, expected Revision) (*sessionBuffer, error) {
	b := s.buffers[id]
	if b == nil {
		return nil, ErrUnknownBuffer
	}
	if b.revision != expected {
		return nil, ErrStaleRevision
	}
	return b, nil
}

func endOfText(start Position, text string) Position {
	lastBreak := strings.LastIndexByte(text, '\n')
	if lastBreak == -1 {
		return Position{Line: start.Line, Byte: start.Byte + len(text)}
	}
	return Position{
		Line: start.Line + strings.Count(text, "\n"),
		Byte: len(text) - lastBreak - 1,
	}
}
