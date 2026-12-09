package main

// The store's edges: which names a thread may carry, what a close does to a
// stream still open, and which blobs a sweep may take away.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A delegated T3 thread keeps its parents' ids percent-encoded in one name, so
// a name is longer than a T3 thread's own id and holds "%". None of that may let
// a name become an option, a path or a shell word.
func TestNameRe(t *testing.T) {
	accept := []string{
		"canvi",
		"mcp:11111111-2222-3333-4444-555555555555",
		"thread:delegated-task:command%3Amcp%3A11111111-2222-3333-4444-555555555555",
		"0",
		"a.b_c-d@e:f",
		strings.Repeat("a", 255),
		strings.Repeat("a", 256),
	}
	for _, s := range accept {
		if !nameRe.MatchString(s) {
			t.Errorf("nameRe rejected %q, a name a thread may carry", s)
		}
	}
	reject := []string{
		"",
		"-flag",     // an option, never a value
		"--force",   // likewise
		"two words", // one name, not two
		"two\ttabs", // any space at all
		"a/b",       // never a path
		"../etc",    // not even a relative one
		"-",
		"a;b", // never a shell word
		"a&b",
		"a|b",
		"a$b",
		"a`b`",
		"a'b",
		`a"b`,
		"a(b)",
		"a b",
		"a\nb", // no line breaks
		"a\rb",
		strings.Repeat("a", 257),
	}
	for _, s := range reject {
		if nameRe.MatchString(s) {
			t.Errorf("nameRe accepted %q, which is not one name", s)
		}
	}
}

func TestNameReAcceptsAThreadIDThatIsNotAnOption(t *testing.T) {
	// Everything a delegated thread is made of, and nothing a terminal or a
	// filesystem would read as instruction.
	id := "thread:delegated-task:command%3Amcp%3A" + strings.Repeat("x", 200)
	if len(id) > 256 || !nameRe.MatchString(id) {
		t.Fatalf("nameRe rejected a %d-character delegated thread id", len(id))
	}
	if nameRe.MatchString("-" + id) {
		t.Fatal("nameRe accepted an id that starts with an option's dash")
	}
}

// A stream left open would hold a shutdown until the runtime kills the process,
// which is what a container does after ten seconds and with an error.
func TestCloseEndsOpenStreams(t *testing.T) {
	st := must(Open(t.TempDir()))
	_, ch := st.Subscribe(-1, "")
	st.emit(Event{A: "aaaaaaa", Type: "meta"})
	select {
	case e := <-ch:
		if e.Seq != 1 {
			t.Fatalf("first event has seq %d, want 1", e.Seq)
		}
	default:
		t.Fatal("no event reached the subscriber")
	}

	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, open := <-ch; open {
		t.Fatal("the subscriber's channel is still open after Close")
	}
	if st.log != nil {
		t.Fatal("the event log is still open after Close")
	}
	if n := len(st.subs); n != 0 {
		t.Fatalf("%d subscribers left after Close, want none", n)
	}

	// A change still on its way during shutdown must not panic, and must not be
	// written to a closed log.
	st.emit(Event{A: "aaaaaaa", Type: "meta"})

	// A shutdown path may close twice.
	if err := st.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// aStore is an artifact whose one version names one blob, plus one blob nothing
// names: what a sweep has to tell apart.
func aStore(t *testing.T) (dir string, kept, orphan File) {
	t.Helper()
	dir = t.TempDir()
	st := must(Open(dir))
	m := &Meta{Title: "Swept", Owner: "alice", Access: "tailnet"}
	must(0, st.Create(m))
	kept = must(st.PutBlob(strings.NewReader("kept by a version")))
	_, err := st.Commit(m.ID, Commit{Base: -1, By: "alice", Put: map[string]File{"index.html": kept}})
	must(0, err)
	orphan = must(st.PutBlob(strings.NewReader("named by nothing")))
	must(0, st.Close())
	return dir, kept, orphan
}

func blobExists(t *testing.T, dir, hash string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, "blobs", hash))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("checking blob %s: %v", hash, err)
	}
	return err == nil
}

func TestGCRemovesOrphansAndKeepsTheRest(t *testing.T) {
	dir, kept, orphan := aStore(t)

	removed, size, err := GC(dir, true, 0)
	if err != nil {
		t.Fatalf("GC --dry-run: %v", err)
	}
	if removed != 1 || size != int64(len("named by nothing")) {
		t.Fatalf("dry run said %d blobs (%d bytes), want one (%d)", removed, size, len("named by nothing"))
	}
	if !blobExists(t, dir, orphan.Hash) {
		t.Fatal("a dry run deleted a blob")
	}

	removed, size, err = GC(dir, false, 0)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}
	if removed != 1 || size != int64(len("named by nothing")) {
		t.Fatalf("gc removed %d blobs (%d bytes), want one (%d)", removed, size, len("named by nothing"))
	}
	if blobExists(t, dir, orphan.Hash) {
		t.Fatal("the orphaned blob is still there")
	}
	if !blobExists(t, dir, kept.Hash) {
		t.Fatal("gc removed a blob a version names")
	}

	// A second sweep finds nothing to do.
	if removed, size, err = GC(dir, false, 0); err != nil || removed != 0 || size != 0 {
		t.Fatalf("second gc = %d, %d, %v; want nothing", removed, size, err)
	}
}

func TestGCKeepsBlobsYoungerThanMinAge(t *testing.T) {
	dir, _, orphan := aStore(t)

	removed, _, err := GC(dir, false, time.Hour)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}
	if removed != 0 {
		t.Fatalf("gc removed %d fresh blobs, want none: an upload in progress is unnamed for a moment", removed)
	}
	if !blobExists(t, dir, orphan.Hash) {
		t.Fatal("gc removed a blob younger than --min-age")
	}

	old := time.Now().Add(-2 * time.Hour)
	must(0, os.Chtimes(filepath.Join(dir, "blobs", orphan.Hash), old, old))
	removed, _, err = GC(dir, false, time.Hour)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}
	if removed != 1 || blobExists(t, dir, orphan.Hash) {
		t.Fatalf("gc removed %d old orphans, want 1", removed)
	}
}

// A version that cannot be read might name any blob, so nothing is removed.
func TestGCFailsSafeOnACorruptVersion(t *testing.T) {
	dir, kept, orphan := aStore(t)
	bad := filepath.Join(dir, "a", "broken", "v", "1.json")
	must(0, os.MkdirAll(filepath.Dir(bad), 0o700))
	must(0, os.WriteFile(bad, []byte("{not json"), 0o600))

	removed, size, err := GC(dir, false, 0)
	if err == nil {
		t.Fatal("gc accepted a corrupt version file")
	}
	if removed != 0 || size != 0 {
		t.Fatalf("gc counted %d blobs (%d bytes) while failing, so it deleted some", removed, size)
	}
	if !blobExists(t, dir, orphan.Hash) || !blobExists(t, dir, kept.Hash) {
		t.Fatal("gc deleted a blob after failing to read a version")
	}
}

// A store with no version at all, or no blobs folder, is not an error.
func TestGCOnAnEmptyStore(t *testing.T) {
	dir := t.TempDir()
	removed, size, err := GC(dir, false, time.Hour)
	if err != nil {
		t.Fatalf("GC on a store that was never opened: %v", err)
	}
	if removed != 0 || size != 0 {
		t.Fatalf("gc = %d, %d; want nothing", removed, size)
	}
}

// A sweep of a store that is open and serving takes the write lock every change
// takes, so it cannot read a half-finished commit as an orphan, and the store
// goes on writing afterwards.
func TestStoreGCSweepsUnderTheLock(t *testing.T) {
	dir := t.TempDir()
	st := must(Open(dir))
	defer st.Close()
	m := &Meta{Title: "Swept while serving", Owner: "alice", Access: "tailnet"}
	must(0, st.Create(m))
	kept := must(st.PutBlob(strings.NewReader("kept by a version")))
	_, err := st.Commit(m.ID, Commit{Base: -1, By: "alice", Put: map[string]File{"index.html": kept}})
	must(0, err)
	orphan := must(st.PutBlob(strings.NewReader("named by nothing")))

	removed, size, err := st.GC(false, 0)
	if err != nil {
		t.Fatalf("Store.GC: %v", err)
	}
	if removed != 1 || size != int64(len("named by nothing")) {
		t.Fatalf("Store.GC removed %d blobs (%d bytes), want one (%d)", removed, size, len("named by nothing"))
	}
	if blobExists(t, dir, orphan.Hash) {
		t.Fatal("Store.GC kept an orphaned blob")
	}
	if !blobExists(t, dir, kept.Hash) {
		t.Fatal("Store.GC removed a blob a version names")
	}

	// The lock it held is released: another write still goes through.
	after := must(st.PutBlob(strings.NewReader("uploaded after the sweep")))
	cur, err := st.Meta(m.ID)
	must(0, err)
	if _, err := st.Commit(m.ID, Commit{Base: cur.Head, By: "alice", Put: map[string]File{"about.html": after}}); err != nil {
		t.Fatalf("commit after the sweep: %v", err)
	}
	if !blobExists(t, dir, kept.Hash) || !blobExists(t, dir, after.Hash) {
		t.Fatal("the commit after the sweep lost a blob it names")
	}
	if removed, _, err = st.GC(false, 0); err != nil || removed != 0 {
		t.Fatalf("the sweep after the commit = %d, %v; want nothing", removed, err)
	}
	if !blobExists(t, dir, after.Hash) {
		t.Fatal("the sweep took a blob the newest version names")
	}
}
