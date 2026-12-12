package editor

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/gdamore/tcell/v2"

	"i/core"
)

type syntaxSpan struct {
	start, end int // Byte offsets within one buffer line.
	color      tcell.Color
}

type syntaxKey struct {
	id       core.BufferID
	path     string
	revision core.Revision
}

func (k syntaxKey) sameBuffer(other syntaxKey) bool {
	return k.id == other.id && k.path == other.path
}

type syntaxResult struct {
	revision core.Revision
	text     []string
	spans    [][]syntaxSpan
}

func (r *syntaxResult) spansAt(revision core.Revision, line int, text string) []syntaxSpan {
	// Never apply old byte offsets to a changed line. Matching lines keep
	// their colors while a new revision is pending.
	if r == nil || line >= len(r.spans) || r.revision != revision && r.text[line] != text {
		return nil
	}
	return r.spans[line]
}

type syntaxRequest struct {
	key    syntaxKey
	ready  time.Time
	ctx    context.Context
	cancel context.CancelFunc
}

// One worker handles the latest requested revision. The wake channel is a
// signal, not a job queue. The mutex only protects requests and results, never
// snapshot reads or lexing.
type syntaxWorker struct {
	mu      sync.Mutex
	wake    chan struct{}
	request *syntaxRequest
	result  *syntaxResult
	closed  bool
}

const syntaxEditDelay = 100 * time.Millisecond

func (e *Editor) bufferSyntax(key syntaxKey) *syntaxResult {
	if e.syntaxOff || key.path == "" {
		if e.syntax != nil {
			e.syntax.clear()
		}
		return nil
	}
	if e.syntax == nil {
		e.syntax = &syntaxWorker{wake: make(chan struct{}, 1)}
		go e.syntax.run(e.session, e.screen)
	}
	return e.syntax.requestSyntax(key)
}

func (w *syntaxWorker) requestSyntax(key syntaxKey) *syntaxResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.request != nil && w.request.key == key {
		return w.result
	}
	var ready time.Time
	if w.request != nil && w.request.key.sameBuffer(key) {
		w.request.cancel()
		ready = time.Now().Add(syntaxEditDelay)
	} else {
		w.clearLocked()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.request = &syntaxRequest{key: key, ready: ready, ctx: ctx, cancel: cancel}
	select {
	case w.wake <- struct{}{}:
	default:
	}
	return w.result
}

func (w *syntaxWorker) clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.clearLocked()
}

func (w *syntaxWorker) clearLocked() {
	if w.request != nil {
		w.request.cancel()
	}
	w.request, w.result = nil, nil
}

func (w *syntaxWorker) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.closed {
		w.clearLocked()
		w.closed = true
		close(w.wake)
	}
}

func (w *syntaxWorker) run(session *core.Session, screen tcell.Screen) {
	var lastRequest *syntaxRequest
	var path string
	var lexer chroma.Lexer
	for range w.wake {
		w.mu.Lock()
		req := w.request
		w.mu.Unlock()
		if req == nil || req == lastRequest {
			continue
		}
		lastRequest = req
		if delay := time.Until(req.ready); delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-req.ctx.Done():
				timer.Stop()
				continue
			}
		}
		if req.ctx.Err() != nil {
			continue
		}
		if req.key.path != path {
			path = req.key.path
			lexer = lexers.Match(path)
			if lexer != nil && lexer.Config().Name == "plaintext" {
				lexer = nil
			}
		}
		if lexer == nil {
			continue
		}
		result := req.highlight(session, lexer)
		w.mu.Lock()
		if w.request == req && result != nil {
			w.result = result
			// If the event queue is full, input already queued will redraw.
			// Holding the lock prevents posting after Close returns.
			_ = screen.PostEvent(tcell.NewEventInterrupt(nil))
		}
		w.mu.Unlock()
	}
}

func (r *syntaxRequest) highlight(session *core.Session, lexer chroma.Lexer) *syntaxResult {
	id, revision := r.key.id, r.key.revision
	info, err := session.BufferInfo(id)
	if err != nil || info.Revision != revision || r.ctx.Err() != nil {
		return nil
	}
	lines, rev, err := session.ReadLines(id, 0, info.LineCount)
	if err != nil || rev != revision || r.ctx.Err() != nil {
		return nil
	}
	return &syntaxResult{revision: rev, text: lines, spans: tokenizeSyntax(r.ctx, lexer, lines)}
}

func tokenizeSyntax(ctx context.Context, lexer chroma.Lexer, lines []string) [][]syntaxSpan {
	// Lex the entire buffer, so multiline tokens work even when their opening
	// delimiter is off screen. Supply the trailing newline some lexers need.
	text := strings.Join(lines, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	iter, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, text)
	if err != nil {
		return nil
	}
	spans := make([][]syntaxSpan, len(lines))
	line, offset := 0, 0
	for token := iter(); token != chroma.EOF; token = iter() {
		if ctx.Err() != nil {
			return nil
		}
		remaining, ok := strings.CutPrefix(text, token.Value)
		if !ok {
			return nil // A lexer that rewrites text cannot provide reliable offsets.
		}
		text = remaining
		color := syntaxColor(token.Type)
		for value := token.Value; value != ""; {
			part, rest, newline := strings.Cut(value, "\n")
			end := offset + len(part)
			if color != tcell.ColorDefault && offset < end {
				spans[line] = append(spans[line], syntaxSpan{offset, end, color})
			}
			offset = end
			if newline {
				line++
				offset = 0
			}
			value = rest
		}
	}
	if text != "" {
		return nil
	}
	return spans
}

func syntaxColor(token chroma.TokenType) tcell.Color {
	switch {
	case token.InCategory(chroma.Comment):
		return tcell.NewHexColor(0xa0958e)
	case token.InCategory(chroma.Keyword):
		return tcell.NewHexColor(0xf6a37a)
	case token.InSubCategory(chroma.LiteralString):
		return tcell.NewHexColor(0xa9c690)
	case token.InCategory(chroma.Literal), token == chroma.NameConstant:
		return tcell.NewHexColor(0xd8b4e2)
	case token.InSubCategory(chroma.NameFunction), token == chroma.NameClass,
		token == chroma.NameTag, token == chroma.GenericHeading, token == chroma.GenericSubheading:
		return tcell.NewHexColor(0x9dc4df)
	case token == chroma.NameAttribute, token.InSubCategory(chroma.NameBuiltin):
		return tcell.NewHexColor(0xe4c180)
	default:
		return tcell.ColorDefault
	}
}
