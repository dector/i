# Editor MVP

## Goals

- Build a Go editor for everyday source-code editing, with a focused subset of Vim behavior rather than exact compatibility.
- Keep the editor core headless so the TUI, future UIs, CLI tools, and agents can use the same editing API.
- Aim for responsive typing, scrolling, and editing in ordinary text files up to about 10 MB. Huge files and giant single-line files are not MVP targets.

## Core and UI

- Run the core and TUI in the same process for the MVP. Use typed Go actions and state queries, not simulated keystrokes, as the core API.
- The core owns the session, buffers, edits, and undo. Buffers share text across views; each view owns its cursor, mode, and selection. Tools can edit a buffer directly without borrowing a view's cursor or changing its mode.
- Apply edits in order within a shared session. Design for multiple tools working on the same live buffers, but ship only the in-process TUI for now.
- Keep Vim key parsing in a reusable Go package with no terminal dependency. It tracks pending keys per view and turns sequences such as `2dw` into typed actions. The TUI reads keys, renders the viewport, and handles display concerns such as tab widths.
- Let clients read a range of lines without copying the entire buffer on every redraw.
- Show absolute line numbers in a fixed TUI gutter. Hide the gutter if the terminal is too narrow to fit it alongside the text.

## Text and edits

- Use a gap buffer of lines, with strings in the live slots. Nearby line insertions use spare slots; a distant line insertion moves string headers, not unchanged text. Replacing an existing line does not require moving the gap. Keep this storage private to the core.
- A position is a zero-based line number and a byte offset within that line. Reject positions that split a UTF-8 code point. Motions step across code points, not bytes; screen columns are separate from buffer positions.
- An edit replaces a half-open range `[start, end)`. Equal endpoints insert text; an empty replacement deletes it.
- Give each buffer a revision. Programmatic edits specify the revision they were based on. A stale edit is rejected so the tool can reread and retry; the core does not merge it.
- Apply edit batches atomically. All ranges refer to the same starting revision. Reject the entire batch if any range is invalid or overlaps another. A successful batch is one undo step.
- Keep one undo history per buffer, shared by all tools. Undo reverses the last edit to that buffer, regardless of who made it.
- Cursors track edits: text inserted or removed before a cursor moves it with the original text; a replacement covering a cursor moves it to the start of the replacement. Typing in Insert mode advances the typing cursor past the inserted text.

## Files and buffers

- Support multiple open files from the first milestone, with one visible pane. Start with `editor a.go b.go`, `:e <path>` to open a file, `:ls` to list buffers, and `:b <number|name>` to switch. Names match the exact filename, without its directory. If multiple buffers share a name, list their numbers and paths and leave the active buffer unchanged. Switching preserves unsaved text, undo history, and the last cursor position in each file.
- Preserve consistent LF or CRLF line endings and whether the file has a final newline. Represent either line-ending style as logical line breaks in the core. Warn before normalizing mixed line endings rather than silently rewriting them.
- Opening a new path in an existing directory starts an empty buffer without creating a file. An untouched new buffer does not block quitting.
- `Ctrl+S` and `:w` save the current buffer. On the first save of a new file, refuse to overwrite anything that appeared at the path after opening it. For existing files, check on save for content changes on disk since the file was opened or last saved. If the file changed externally, refuse to overwrite it and suggest `:w+`.
- `:w+` saves a copy in the same directory without overwriting anything. It adds `-N` before the extension, using one more than the highest existing suffix (starting at `1`). For example, with `README.md` and `README-1.md` present, it writes `README-2.md`. The buffer stays attached to the original path and keeps its unsaved status.
- The status bar and buffer list show an orange `*` after a modified filename, or before it if the name would be clipped. The status bar keeps the marker at the right edge while showing a message or prompt.
- `:q` exits only when all buffers are clean; otherwise it names the unsaved files. `:wq` saves the current buffer and then follows the same quit rule. If saving fails, the editor stays open. `:q!` exits and discards unsaved changes in all buffers.
- The `:` prompt is a small command set, not a general Ex parser. File operations are also available directly through the core API.

## Vim behavior

| Area | MVP behavior |
| --- | --- |
| Modes | Normal, Insert, characterwise Visual (`v`), and linewise Visual (`V`). `Esc` returns to Normal. |
| Movement | `h j k l`, `w e b W E B`, and `0 $`. `J` and `K` move down and up five lines per count in Normal and both Visual modes. They are standalone jumps, not operator motions (`dJ` and `dK` are unsupported). `b` and `B` move backward to a word start. `gg` and `G` jump to the first and last file lines; `42G` (or `42gg`) jumps to line 42. Lowercase word motions use Vim-style word boundaries; uppercase word motions use runs of non-whitespace. |
| Scrolling | `Ctrl-d` / `Ctrl-u` for half-page movement; `Ctrl-f` / `Ctrl-b` for full-page movement. |
| Inserting and replacing | `i` inserts at the cursor, `a` after it, and `A` at the end of the line. `o` / `O` open a line below / above, and `r` replaces one character. Enter in Insert mode and `o` / `O` copy the current indentation. Shift+Enter acts like Enter when the terminal reports it. |
| Operators | `d` and `c` with supported motions (for example `dw`, `d$`, and `cw`), `dd` and `cc` for whole lines, and `d` or `c` on a Visual selection. `x` deletes a counted number of characters under the cursor without crossing a line break. An operator applies to the range as a single action rather than moving the cursor and then deleting. |
| Indentation | In Normal mode, `>>` indents and `<<` outdents the current line. A leading count shifts that many lines, starting at the current line (for example, `2>>`). In linewise Visual mode (`V`), a single `>` or `<` shifts all selected lines once. These bindings do not apply in characterwise Visual mode. |
| Yank and paste | `y`, `yy`, `p`, and `P`, using one unnamed register that distinguishes characterwise from linewise text. |
| Undo and redo | `u` and `Ctrl-r`. |
| Counts | One leading count, e.g. `5j`, `3w`, `2dd`, or `2dw`. No counts on both sides of an operator. |
| Search | `/` and `?` for literal search; `n` and `N` repeat in the same or opposite direction. |

## Build order

1. Build the headless core: open several files, read visible lines, replace text, undo, and save while preserving line endings and checking for external changes.
2. Add the one-pane TUI and reusable key parser. The first demo opens two source files, switches between them, makes and undoes an edit with `h j k l`, `i`, `Esc`, and `u`, then saves and quits. Verify that unsaved work survives a switch and blocks an accidental quit.
3. Fill out the rest of the MVP commands. Benchmark local typing, repeated newline insertion near the top of a file with many short lines, alternating distant line insertions, and scattered multiline batches on files around the 10 MB target. Use the results to decide whether the storage needs to change.

## Out of scope

- Splits, tabs, remote clients, and an RPC protocol.
- Automatic merge or conflict resolution, file watchers, and automatic reload.
- Full Vim compatibility, text objects, named registers, clipboard integration, and a general Ex command language.
- Regex search, smart case, incremental search, search-and-replace, and save-all commands.

The terminal library and exact Go package layout are not decided here.
