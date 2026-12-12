package core

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var (
	// ErrFileChanged means saving would overwrite an external change.
	ErrFileChanged = errors.New("file changed on disk; not saved")
	// ErrMixedLineEndings means a file uses both LF and CRLF line breaks.
	ErrMixedLineEndings = errors.New("mixed LF and CRLF line endings; not opened")
	// ErrNoFile means the buffer is not backed by a file.
	ErrNoFile = errors.New("buffer has no file")
)

type bufferFile struct {
	path    string
	eol     string
	hash    [sha256.Size]byte
	saved   Revision
	missing bool // The path did not exist when the buffer was opened.
}

// BufferStatus describes an open buffer and whether its text is unsaved.
// Path is empty for buffers that were created in memory.
type BufferStatus struct {
	ID    BufferID
	Path  string
	Dirty bool
}

// Buffers returns the open buffers in ID order.
func (s *Session) Buffers() []BufferStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	statuses := make([]BufferStatus, 0, len(s.buffers))
	for id, b := range s.buffers {
		status := BufferStatus{ID: id, Dirty: b.state != 1}
		if b.file != nil {
			status.Path = b.file.path
			status.Dirty = b.state != b.file.saved
		}
		statuses = append(statuses, status)
	}
	slices.SortFunc(statuses, func(a, b BufferStatus) int { return cmp.Compare(a.ID, b.ID) })
	return statuses
}

// OpenFile loads a UTF-8 file or opens an empty buffer for a new file in an
// existing directory. If the path is already open it returns that buffer ID.
func (s *Session) OpenFile(path string) (BufferID, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return 0, err
	}
	path = filepath.Join(dir, filepath.Base(abs))

	s.mu.Lock()
	defer s.mu.Unlock()
	if id := s.openBufferID(path); id != 0 {
		return id, nil
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	if err == nil && resolved != path {
		path = resolved
		if id := s.openBufferID(path); id != 0 {
			return id, nil
		}
	}
	// Use Lstat via readRegularFile so a dangling symlink isn't treated as absent.
	data, _, err := readRegularFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		buf, _ := NewBuffer("")
		return s.addBuffer(buf, &bufferFile{path: path, eol: "\n", saved: 1, missing: true}), nil
	}
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	text := string(data)
	eol := "\n"
	if crlf := strings.Count(text, "\r\n"); crlf > 0 {
		if crlf != strings.Count(text, "\n") {
			return 0, fmt.Errorf("%s: %w", path, ErrMixedLineEndings)
		}
		eol = "\r\n"
		text = strings.ReplaceAll(text, eol, "\n")
	}
	buf, err := NewBuffer(text)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return s.addBuffer(buf, &bufferFile{path: path, eol: eol, hash: sha256.Sum256(data), saved: 1}), nil
}

// The caller must hold the session lock.
func (s *Session) openBufferID(path string) BufferID {
	for id, b := range s.buffers {
		if b.file != nil && b.file.path == path {
			return id
		}
	}
	return 0
}

// SaveFile writes a file-backed buffer, preserving its line ending style.
// It refuses to overwrite a newly appeared file or one that changed on disk.
func (s *Session) SaveFile(id BufferID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.buffers[id]
	if b == nil {
		return ErrUnknownBuffer
	}
	f := b.file
	if f == nil {
		return ErrNoFile
	}
	if !f.missing && b.state == f.saved {
		_, err := f.checkDisk()
		return err
	}
	text, err := b.fileText()
	if err != nil {
		return err
	}
	if err := f.write(text); err != nil {
		return fmt.Errorf("%s: %w", f.path, err)
	}
	f.hash = sha256.Sum256([]byte(text))
	f.saved = b.state
	f.missing = false
	return nil
}

// SaveFileCopy writes the buffer to a numbered sibling without overwriting
// any existing file. It returns the new path and leaves the buffer unchanged.
func (s *Session) SaveFileCopy(id BufferID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.buffers[id]
	if b == nil {
		return "", ErrUnknownBuffer
	}
	if b.file == nil {
		return "", ErrNoFile
	}

	dir, base := filepath.Dir(b.file.path), filepath.Base(b.file.path)
	ext := filepath.Ext(base)
	if ext == base { // Treat a leading dot alone as part of the name, e.g. .env.
		ext = ""
	}
	prefix := strings.TrimSuffix(base, ext) + "-"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var highest uint64
	for _, entry := range entries {
		number, ok := strings.CutPrefix(entry.Name(), prefix)
		if !ok {
			continue
		}
		number, ok = strings.CutSuffix(number, ext)
		if !ok {
			continue
		}
		if n, err := strconv.ParseUint(number, 10, 64); err == nil {
			highest = max(highest, n)
		}
	}

	text, err := b.fileText()
	if err != nil {
		return "", err
	}
	for highest < math.MaxUint64 {
		highest++
		path := filepath.Join(dir, prefix+strconv.FormatUint(highest, 10)+ext)
		if s.openBufferID(path) != 0 {
			continue
		}
		target := bufferFile{path: path, missing: true}
		if err := target.write(text); err != nil {
			if errors.Is(err, ErrFileChanged) {
				continue // An entry appeared after the directory scan.
			}
			return "", fmt.Errorf("%s: %w", path, err)
		}
		return path, nil
	}
	return "", fmt.Errorf("%s: no available numbered filename", b.file.path)
}

func (b *sessionBuffer) fileText() (string, error) {
	lines, err := b.text.ReadLines(0, b.text.LineCount())
	if err != nil {
		return "", err
	}
	return strings.Join(lines, b.file.eol), nil
}

func (f *bufferFile) write(text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".editor-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := io.WriteString(tmp, text); err != nil {
		return err
	}
	if f.missing {
		if err := tmp.Close(); err != nil {
			return err
		}
		// Publish the completed file atomically without replacing an existing entry.
		err := os.Link(tmp.Name(), f.path)
		if errors.Is(err, fs.ErrExist) {
			return ErrFileChanged
		}
		return err
	}
	mode, err := f.checkDisk()
	if err != nil {
		return err
	}
	if err := tmp.Chmod(mode.Perm()); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.path)
}

var errNotRegular = errors.New("not a regular file")

func (f *bufferFile) checkDisk() (fs.FileMode, error) {
	data, mode, err := readRegularFile(f.path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, errNotRegular) {
		return 0, ErrFileChanged
	}
	if err != nil {
		return 0, err
	}
	if sha256.Sum256(data) != f.hash {
		return 0, ErrFileChanged
	}
	return mode, nil
}

func readRegularFile(path string) ([]byte, fs.FileMode, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errNotRegular
	}
	data, err := os.ReadFile(path)
	return data, info.Mode(), err
}
