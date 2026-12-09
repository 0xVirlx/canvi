package main

// The reverse-proxy flags: serve only widens its socket when told to, and
// identity comes from the header it is told to believe. And the other half of
// the wiring: which thread a command says it is, and how a delivered comment
// reaches it.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestThreadIDFromTheEnvironment(t *testing.T) {
	t.Run("prefers CANVI_THREAD_ID", func(t *testing.T) {
		t.Setenv("CANVI_THREAD_ID", "thread:delegated-task:command%3Amcp%3Aabcdef")
		t.Setenv("T3CODE_THREAD_ID", "mcp:11111111-2222-3333-4444-555555555555")
		if got := threadID(); got != "thread:delegated-task:command%3Amcp%3Aabcdef" {
			t.Fatalf("threadID() = %q, want the CANVI_THREAD_ID override", got)
		}
	})
	t.Run("falls back to T3CODE_THREAD_ID", func(t *testing.T) {
		t.Setenv("CANVI_THREAD_ID", "")
		t.Setenv("T3CODE_THREAD_ID", "mcp:11111111-2222-3333-4444-555555555555")
		if got := threadID(); got != "mcp:11111111-2222-3333-4444-555555555555" {
			t.Fatalf("threadID() = %q, want T3CODE_THREAD_ID", got)
		}
	})
	t.Run("empty outside a thread", func(t *testing.T) {
		t.Setenv("CANVI_THREAD_ID", "")
		t.Setenv("T3CODE_THREAD_ID", "")
		if got := threadID(); got != "" {
			t.Fatalf("threadID() = %q, want nothing", got)
		}
	})
}

func TestDeliverCommandDefaultsToTheT3Command(t *testing.T) {
	self := must(os.Executable())
	t.Setenv("CANVI_T3", self) // the t3 command this machine would deliver with
	cmd := deliverCommand("", "thread:abc")
	if want := []string{self, "thread", "send", "thread:abc", "-"}; !slices.Equal(cmd.Args, want) {
		t.Fatalf("deliverCommand() = %q, want %q", cmd.Args, want)
	}
}

// A command of the person's own is run directly: no shell, the thread as its
// one argument, and the question of who is talking in its environment.
func TestDeliverCommandUsesACustomCommandWithoutAShell(t *testing.T) {
	cmd := deliverCommand("/usr/local/bin/my-agent", "thread:abc")
	if want := []string{"/usr/local/bin/my-agent", "thread:abc"}; !slices.Equal(cmd.Args, want) {
		t.Fatalf("deliverCommand() = %q, want %q", cmd.Args, want)
	}
	for _, want := range []string{"CANVI_THREAD_ID=thread:abc", "CANVI_COMMENT_THREAD_ID=thread:abc"} {
		if !slices.Contains(cmd.Env, want) {
			t.Errorf("the delivered command's environment lacks %s", want)
		}
	}
}

func TestServeRefusesNonLoopbackWithoutTrustProxy(t *testing.T) {
	if err := serve("", "0.0.0.0:0", "http://127.0.0.1:0", "", false, "", 0); err == nil {
		t.Fatal("serve accepted a non-loopback address without --trust-proxy")
	}
}

// The built-in sweep runs on the server's own clock, and ends as soon as the
// server is told to stop: a container needs neither a cron job nor a timer, and
// a shutdown never waits for the next tick.
func TestRunPeriodicGCSweepsAndStops(t *testing.T) {
	dir := t.TempDir()
	st := must(Open(dir))
	defer st.Close()
	orphan := must(st.PutBlob(strings.NewReader("named by nothing")))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runPeriodicGC(ctx, st, 15*time.Millisecond, 0)
	}()

	gone := false
	for i := 0; i < 400 && !gone; i++ {
		time.Sleep(5 * time.Millisecond)
		gone = !blobExists(t, dir, orphan.Hash)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runPeriodicGC did not return after its context ended")
	}
	if !gone {
		t.Fatal("the periodic sweep never removed an orphaned blob")
	}
}

// --gc-interval is off unless asked for, and a period of zero or less is a typo
// rather than a way to ask for no sweep.
func TestParseGCInterval(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
		bad  bool
	}{
		{"", 0, false}, // not set: no sweep, exactly as before the flag existed
		{"168h", 168 * time.Hour, false},
		{"90s", 90 * time.Second, false},
		{"0", 0, true},
		{"0s", 0, true},
		{"-5m", 0, true},
		{"weekly", 0, true},
	}
	for _, c := range cases {
		got, err := parseGCInterval(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("parseGCInterval(%q) = %s, want an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseGCInterval(%q): %v", c.in, err)
		} else if got != c.want {
			t.Errorf("parseGCInterval(%q) = %s, want %s", c.in, got, c.want)
		}
	}
	if _, err := parseGCInterval("0s"); err == nil || !strings.Contains(err.Error(), "gc-interval must be positive") {
		t.Errorf("a zero period failed with %v, want the hint that it must be positive", err)
	}
}

func TestWhoDefaultsToTheTailscaleHeader(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.Header.Set(defaultIDHeader, "someone@example.ts.net")
	if got := (&Server{}).who(r); got != "someone@example.ts.net" {
		t.Fatalf("who() = %q, want the login from %s", got, defaultIDHeader)
	}
}

func TestWhoUsesTheIdentityHeaderItIsGiven(t *testing.T) {
	sv := &Server{idHeader: "Remote-User"}
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.Header.Set("Remote-User", "alice@example.com")
	r.Header.Set("X-Dev-User", "dev@example.com")
	r.Header.Set("Tailscale-User-Login", "anyone@example.ts.net")
	if got := sv.who(r); got != "alice@example.com" {
		t.Fatalf("who() = %q, want the login from Remote-User alone", got)
	}
}

func TestHandlerBehindAProxy(t *testing.T) {
	sv := &Server{
		st:       must(Open(t.TempDir())),
		url:      "https://canvi.example.com",
		addr:     "127.0.0.1:7070",
		idHeader: "Remote-User",
	}
	h := sv.Handler()
	call := func(host, user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/me", nil)
		r.Host = host
		if user != "" {
			r.Header.Set("Remote-User", user)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if w := call("wrong.example", "alice@example.com"); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("a request for another site's name answered %d, want %d", w.Code, http.StatusMisdirectedRequest)
	}
	if w := call("canvi.example.com", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("a request with no identity answered %d, want %d", w.Code, http.StatusUnauthorized)
	}
	w := call("canvi.example.com", "alice@example.com")
	if w.Code != http.StatusOK {
		t.Fatalf("a request from the proxy answered %d, want %d: %s", w.Code, http.StatusOK, w.Body)
	}
	var me map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil {
		t.Fatalf("the answer is not JSON: %v", err)
	}
	if want := map[string]string{"login": "alice@example.com", "url": "https://canvi.example.com"}; me["login"] != want["login"] || me["url"] != want["url"] {
		t.Fatalf("answer = %v, want %v", me, want)
	}
}

// A typed artifact owns project/ alone: the type's own files reach a version
// from its layer, not from the version's file map. Publishing a whole download
// back therefore sends every file, and one that did not change is dropped from
// the write. That is only safe for the type's files. Replacing everything
// (keep=0, what `canvi publish --replace` sends) starts the new version from an
// empty map, so dropping an unchanged project/ file there silently loses it.
func TestReplaceKeepsUnchangedProjectFilesOfATypedArtifact(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	sv := &Server{st: st, url: "https://canvi.example.com", addr: "127.0.0.1:7070", idHeader: "Remote-User"}
	if err := sv.seedTypes(); err != nil {
		t.Fatalf("seeding the built-in types: %v", err)
	}
	h := sv.Handler()
	call := func(method, target string, in any) (int, []byte) {
		t.Helper()
		body, err := json.Marshal(in)
		if err != nil {
			t.Fatalf("building %s %s: %v", method, target, err)
		}
		r := httptest.NewRequest(method, target, strings.NewReader(string(body)))
		r.Host = "canvi.example.com"
		r.Header.Set("Remote-User", "alice@example.com")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Canvi", "1") // a write from a client, not a page elsewhere
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}

	code, out := call("POST", "/api/a", map[string]any{"title": "Notes", "type": "doc"})
	if code != http.StatusOK {
		t.Fatalf("creating a doc answered %d: %s", code, out)
	}
	var made struct{ Artifact view }
	if err := json.Unmarshal(out, &made); err != nil {
		t.Fatalf("the answer is not JSON: %v", err)
	}
	id := made.Artifact.ID
	if made.Artifact.Head == 0 {
		t.Fatalf("a new doc has no version: %s", out)
	}

	files := func() map[string]File {
		t.Helper()
		m, err := sv.st.Meta(id)
		if err != nil {
			t.Fatalf("reading the artifact: %v", err)
		}
		f, _, err := sv.st.Files(id, m.Head)
		if err != nil {
			t.Fatalf("reading the files at v%d: %v", m.Head, err)
		}
		return f
	}
	head := func() int {
		t.Helper()
		m, err := sv.st.Meta(id)
		if err != nil {
			t.Fatalf("reading the artifact: %v", err)
		}
		return m.Head
	}
	commit := func(keep bool, put map[string]any) (int, []byte) {
		t.Helper()
		q := "?base=" + strconv.Itoa(head()) + "&msg=test"
		if !keep {
			q += "&keep=0" // what --replace asks for
		}
		return call("POST", "/api/a/"+id+"/v"+q, map[string]any{"files": put})
	}
	text := func(hash string) string {
		t.Helper()
		b, err := os.ReadFile(sv.st.BlobPath(hash))
		if err != nil {
			t.Fatalf("reading the blob %s: %v", hash, err)
		}
		return string(b)
	}

	if code, out := commit(true, map[string]any{"project/a.html": "<p>a</p>", "project/b.html": "<p>b</p>"}); code != http.StatusOK {
		t.Fatalf("writing two pages answered %d: %s", code, out)
	}
	before := files()
	if _, has := before["project/a.html"]; !has {
		t.Fatalf("project/a.html was not written: %v", before)
	}
	owned := before["index.html"].Hash // the editor the type brings
	if owned == "" {
		t.Fatalf("a doc has no index.html from its type: %v", before)
	}

	code, out = commit(false, map[string]any{
		"project/a.html": "<p>a</p>",  // unchanged, as a download published back sends it
		"project/c.html": "<p>c</p>",  // new
		"index.html":     text(owned), // unchanged, owned by the type
	})
	if code != http.StatusOK {
		t.Fatalf("replacing a doc answered %d: %s", code, out)
	}
	after := files()
	if after["project/a.html"] != before["project/a.html"] {
		t.Errorf("project/a.html did not survive the replace: %v, want %v", after["project/a.html"], before["project/a.html"])
	}
	if _, has := after["project/c.html"]; !has {
		t.Errorf("project/c.html was not written: %v", after)
	}
	if _, has := after["project/b.html"]; has {
		t.Errorf("project/b.html was kept by a replace: %v", after)
	}
	if after["index.html"].Hash != owned {
		t.Errorf("index.html changed to %q, want the type's %q", after["index.html"].Hash, owned)
	}

	if code, out := commit(true, map[string]any{"index.html": "<p>mine now</p>"}); code != http.StatusBadRequest {
		t.Errorf("writing the type's own file answered %d, want %d: %s", code, http.StatusBadRequest, out)
	}
}
