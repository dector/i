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
