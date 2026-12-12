package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"i/core"
)

func TestSavePreservesLineEndingsAndFinalNewline(t *testing.T) {
	cases := []struct{ name, before, after string }{
		{"LF with final newline", "a\nb\n", "a\nadded\nb\n"},
		{"LF without final newline", "a\nb", "a\nadded\nb"},
		{"CRLF with final newline", "a\r\nb\r\n", "a\r\nadded\r\nb\r\n"},
		{"CRLF without final newline", "a\r\nb", "a\r\nadded\r\nb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session, id, path := openTestFile(t, tc.before)
			info, err := session.BufferInfo(id)
			if err != nil {
				t.Fatal(err)
			}
			at := core.Position{Line: 1}
			if _, err := session.Replace(id, info.Revision, at, at, "added\n"); err != nil {
				t.Fatal(err)
			}
			if err := session.SaveFile(id); err != nil {
				t.Fatal(err)
			}
			assertFileText(t, path, tc.after)
			if session.Buffers()[0].Dirty {
				t.Fatal("buffer is dirty after a successful save")
			}
		})
	}
}

func TestSaveRefusesExternalChanges(t *testing.T) {
	session, id, path := openTestFile(t, "initial\n")
	revision := assertSessionText(t, session, id, "initial\n")
	start, end := core.Position{}, core.Position{Byte: 1}
	revision, err := session.Replace(id, revision, start, end, "I")
	if err != nil {
		t.Fatal(err)
	}
	if err := session.SaveFile(id); err != nil {
		t.Fatal(err)
	}
	assertFileText(t, path, "Initial\n")
	revision, err = session.Replace(id, revision, start, start, "local ")
	if err != nil {
		t.Fatal(err)
	}
	// Use a same-size external edit so checking only the file length would miss it.
	const external = "Xnitial\n"
	if err := os.WriteFile(path, []byte(external), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveFile(id); !errors.Is(err, core.ErrFileChanged) {
		t.Fatalf("save = %v; want ErrFileChanged", err)
	}
	assertFileText(t, path, external)
	if got := assertSessionText(t, session, id, "local Initial\n"); got != revision {
		t.Fatalf("failed save changed the revision: %d → %d", revision, got)
	}
	if !session.Buffers()[0].Dirty {
		t.Fatal("failed save marked the unsaved buffer clean")
	}
}

func TestSaveFileCopyUsesHighestNumberAndLeavesBufferUnchanged(t *testing.T) {
	session, id, path := openTestFile(t, "initial\r\n")
	dir := filepath.Dir(path)
	for _, name := range []string{"sample-1.go", "sample-3.go", "sample-99.txt", "other-99.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("other file"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Even a directory occupies a numbered name.
	if err := os.Mkdir(filepath.Join(dir, "sample-5.go"), 0o700); err != nil {
		t.Fatal(err)
	}
	at := core.Position{}
	revision, err := session.Replace(id, 1, at, at, "local\n")
	if err != nil {
		t.Fatal(err)
	}
	before := session.Buffers()[0]
	for _, name := range []string{"sample-6.go", "sample-7.go"} {
		want := filepath.Join(dir, name)
		got, err := session.SaveFileCopy(id)
		if err != nil || got != want {
			t.Fatalf("SaveFileCopy = %q, %v; want %q", got, err, want)
		}
		assertFileText(t, got, "local\r\ninitial\r\n")
	}
	assertFileText(t, path, "initial\r\n")
	assertFileText(t, filepath.Join(dir, "sample-3.go"), "other file")
	if got := session.Buffers()[0]; got != before {
		t.Fatalf("buffer status = %+v; want %+v", got, before)
	}
	if got := assertSessionText(t, session, id, "local\ninitial\n"); got != revision {
		t.Fatalf("revision = %d; want %d", got, revision)
	}
}

func TestSaveFileCopyWithoutExtension(t *testing.T) {
	for _, name := range []string{"README", ".env"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			session := new(core.Session)
			id, err := session.OpenFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := session.SaveFileCopy(id)
			if want := path + "-1"; err != nil || got != want {
				t.Fatalf("SaveFileCopy = %q, %v; want %q", got, err, want)
			}
			assertFileText(t, got, "")
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("Lstat of original = %v; want ErrNotExist", err)
			}
		})
	}
}

func TestSaveNewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.go")
	session := new(core.Session)
	id, err := session.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("after open, Lstat = %v; want ErrNotExist", err)
	}
	if status := session.Buffers()[0]; status.Dirty {
		t.Fatalf("new buffer is dirty: %+v", status)
	}
	assertSessionText(t, session, id, "")
	if err := session.SaveFile(id); err != nil {
		t.Fatal(err)
	}
	assertFileText(t, path, "")

	rev := assertSessionText(t, session, id, "")
	at := core.Position{}
	if _, err := session.Replace(id, rev, at, at, "package main\n"); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveFile(id); err != nil {
		t.Fatal(err)
	}
	assertFileText(t, path, "package main\n")
}

func TestFirstSaveRefusesNewlyAppearedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.go")
	session := new(core.Session)
	id, err := session.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rev := assertSessionText(t, session, id, "")
	at := core.Position{}
	rev, err = session.Replace(id, rev, at, at, "local\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if reopened, err := session.OpenFile(path); err != nil || reopened != id {
		t.Fatalf("reopen = %d, %v; want original buffer %d", reopened, err, id)
	}
	if err := session.SaveFile(id); !errors.Is(err, core.ErrFileChanged) {
		t.Fatalf("save = %v; want ErrFileChanged", err)
	}
	assertFileText(t, path, "external\n")
	if got := assertSessionText(t, session, id, "local\n"); got != rev || !session.Buffers()[0].Dirty {
		t.Fatalf("failed save changed the buffer state (revision %d → %d)", rev, got)
	}
}

func TestNewFileRequiresExistingParentAndUnusedName(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing", "new.go")
	session := new(core.Session)
	for _, path := range []string{missing, dir} {
		if _, err := session.OpenFile(path); err == nil {
			t.Errorf("opened invalid new-file path %s", path)
		}
	}
	if len(session.Buffers()) != 0 {
		t.Fatal("failed opens created buffers")
	}
	t.Run("dangling symlink", func(t *testing.T) {
		link := filepath.Join(dir, "dangling.go")
		if err := os.Symlink(filepath.Join(dir, "target.go"), link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := session.OpenFile(link); err == nil {
			t.Fatal("opened a dangling symlink as a new file")
		}
	})
}

func openTestFile(t *testing.T, text string) (*core.Session, core.BufferID, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.go")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	session := new(core.Session)
	id, err := session.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return session, id, path
}

func assertFileText(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != want {
		t.Fatalf("file = %q; want %q", got, want)
	}
}
