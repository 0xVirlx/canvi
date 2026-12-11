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

// ---- the endpoints upstream added: the machine list and the chat rail

// A server built as the serve path builds it, behind a reverse proxy that sets
// Remote-User, so every request below carries its identity the same way a real
// one does. The machine list is the map serve() starts with, not a nil one.
func proxyServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	sv := &Server{
		st:       st,
		url:      "https://canvi.example.com",
		addr:     "127.0.0.1:7070",
		idHeader: "Remote-User",
		machines: machineList{nodes: map[string]machine{}},
	}
	return sv.Handler()
}

// callAPI is one request through the whole handler: the identity header, the
// cross-site write check, and an actor header for a node's own writes.
func callAPI(t *testing.T, h http.Handler, method, target, user, actor string, in any) (int, []byte) {
	t.Helper()
	var req *http.Request
	if in == nil {
		req = httptest.NewRequest(method, target, nil)
	} else {
		body, err := json.Marshal(in)
		if err != nil {
			t.Fatalf("building %s %s: %v", method, target, err)
		}
		req = httptest.NewRequest(method, target, strings.NewReader(string(body)))
	}
	req.Host = "canvi.example.com"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Canvi", "1") // a write from a client, not from a page elsewhere
	if user != "" {
		req.Header.Set("Remote-User", user)
	}
	if actor != "" {
		req.Header.Set("X-Canvi-Actor", actor)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes()
}

// A machine names itself only to its owner: the login the proxy says is the one
// that gets it back in the list, and nobody else sees it there.
func TestMachinesAreListedOnlyToTheirOwner(t *testing.T) {
	h := proxyServer(t)
	beat := func(user, host string) (int, []byte) {
		t.Helper()
		return callAPI(t, h, "POST", "/api/machines/heartbeat", user, "", map[string]any{"host": host})
	}
	list := func(user string) []machine {
		t.Helper()
		code, out := callAPI(t, h, "GET", "/api/machines", user, "", nil)
		if code != http.StatusOK {
			t.Fatalf("the list answered %d for %s: %s", code, user, out)
		}
		var got []machine
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatalf("the list is not JSON: %v", err)
		}
		return got
	}

	before := time.Now().UTC()
	if code, out := beat("alice@example.com", "workstation"); code != http.StatusOK {
		t.Fatalf("alice's heartbeat answered %d: %s", code, out)
	}
	if code, out := beat("bob@example.com", "laptop"); code != http.StatusOK {
		t.Fatalf("bob's heartbeat answered %d: %s", code, out)
	}

	alice := list("alice@example.com")
	if len(alice) != 1 || alice[0].Host != "workstation" {
		t.Fatalf("alice sees %v, want her own workstation alone", alice)
	}
	if alice[0].Seen.Before(before) || time.Since(alice[0].Seen) > time.Minute {
		t.Errorf("the machine was seen at %s, want the moment it said so", alice[0].Seen)
	}
	if bob := list("bob@example.com"); len(bob) != 1 || bob[0].Host != "laptop" {
		t.Fatalf("bob sees %v, want his own laptop alone", bob)
	}

	// The identity is the proxy's header, so none of it works without one, and a
	// host is one plain name or the heartbeat is refused.
	if code, _ := beat("", "workstation"); code != http.StatusUnauthorized {
		t.Errorf("a heartbeat with no identity answered %d, want %d", code, http.StatusUnauthorized)
	}
	if code, _ := callAPI(t, h, "GET", "/api/machines", "", "", nil); code != http.StatusUnauthorized {
		t.Errorf("the list with no identity answered %d, want %d", code, http.StatusUnauthorized)
	}
	for _, host := range []string{"two words", "-flag", "a/b", ""} {
		if code, _ := beat("alice@example.com", host); code != http.StatusBadRequest {
			t.Errorf("a heartbeat naming %q answered %d, want %d", host, code, http.StatusBadRequest)
		}
	}
	if got := list("alice@example.com"); len(got) != 1 {
		t.Errorf("a refused heartbeat changed alice's list: %v", got)
	}
}

// chatWith is one owner's session with one machine, as the shell writes it.
func chatWith(login, host, text string) map[string]any {
	return map[string]any{
		"host": host, "owner": login, "title": "Ask about this",
		"agent": "requested",
		"msgs":  []any{map[string]any{"by": login, "text": text, "time": time.Now().UTC().Format(time.RFC3339Nano)}},
	}
}

func newArtifact(t *testing.T, h http.Handler, owner string) string {
	t.Helper()
	code, out := callAPI(t, h, "POST", "/api/a", owner, "", map[string]any{"title": "Notes"})
	if code != http.StatusOK {
		t.Fatalf("publishing answered %d: %s", code, out)
	}
	var made struct{ Artifact view }
	if err := json.Unmarshal(out, &made); err != nil {
		t.Fatalf("the answer is not JSON: %v", err)
	}
	return made.Artifact.ID
}

func listedChats(t *testing.T, h http.Handler, id, login string) (int, []Doc) {
	t.Helper()
	code, out := callAPI(t, h, "GET", "/api/a/"+id+"/chat/", login, "", nil)
	if code != http.StatusOK {
		return code, nil
	}
	var docs []Doc
	if err := json.Unmarshal(out, &docs); err != nil {
		t.Fatalf("the chat list is not JSON: %v", err)
	}
	return code, docs
}

// A chat is its owner's alone, even behind a role that may write everything
// else: an editor of the artifact reads no chat, and cannot reach the document
// the rail would have shown either.
func TestChatIsVisibleOnlyToItsOwner(t *testing.T) {
	const alice, bob = "alice@example.com", "bob@example.com"
	h := proxyServer(t)
	id := newArtifact(t, h, alice)

	code, out := callAPI(t, h, "PUT", "/api/a/"+id+"/d/_chats/s1", alice, "", chatWith(alice, "workstation", "What is on this page?"))
	if code != http.StatusOK {
		t.Fatalf("starting a chat answered %d: %s", code, out)
	}
	if code, docs := listedChats(t, h, id, alice); code != http.StatusOK || len(docs) != 1 {
		t.Fatalf("the owner's rail answered %d with %d chats, want one: %s", code, len(docs), out)
	}

	// Bob is an editor of the artifact and still sees no chat of alice's.
	if code, out := callAPI(t, h, "PATCH", "/api/a/"+id, alice, "", map[string]any{"grants": map[string]any{bob: "edit"}}); code != http.StatusOK {
		t.Fatalf("sharing the artifact with bob answered %d: %s", code, out)
	}
	if code, docs := listedChats(t, h, id, bob); code != http.StatusOK || len(docs) != 0 {
		t.Errorf("bob's rail answered %d with %v, want no chats", code, docs)
	}
	if code, out := callAPI(t, h, "GET", "/api/a/"+id+"/d/_chats/s1", bob, "", nil); code != http.StatusNotFound {
		t.Errorf("bob read alice's chat document: %d %s, want %d", code, out, http.StatusNotFound)
	}
	if code, out := callAPI(t, h, "GET", "/api/a/"+id+"/d/_chats/", bob, "", nil); code != http.StatusOK || strings.TrimSpace(string(out)) != "[]" && strings.TrimSpace(string(out)) != "null" {
		t.Errorf("bob's _chats listing answered %d: %s, want an empty list", code, out)
	}
	// He cannot answer for her either: ownership never moves.
	if code, _ := callAPI(t, h, "PUT", "/api/a/"+id+"/d/_chats/s1", bob, "", chatWith(bob, "workstation", "hijacked")); code != http.StatusBadRequest {
		t.Errorf("bob rewrote alice's chat: %d, want %d", code, http.StatusBadRequest)
	}
	// The identity header is the only door, as it is for every other route.
	if code, _ := callAPI(t, h, "GET", "/api/a/"+id+"/chat/", "", "", nil); code != http.StatusUnauthorized {
		t.Errorf("the rail with no identity answered %d, want %d", code, http.StatusUnauthorized)
	}
	if code, docs := listedChats(t, h, id, alice); code != http.StatusOK || len(docs) != 1 {
		t.Errorf("alice's own rail answered %d with %d chats, want one", code, len(docs))
	}
}

// The node that opens a chat records the T3 thread it did it in. A delegated
// thread's id percent-encodes its parents' and runs past the length a plain
// name has, which is why the name here is the widened one upstream's chat.go
// is checked against.
func TestChatRecordsADelegatedThreadID(t *testing.T) {
	const alice = "alice@example.com"
	h := proxyServer(t)
	id := newArtifact(t, h, alice)
	actor := `{"host":"workstation"}` // the node's own machine, with no thread yet

	// One message, sent once: a chat only grows, so every write below repeats it
	// unchanged and moves nothing but the thread the session was opened in.
	msg := map[string]any{"by": alice, "text": "Open a session for me", "time": time.Now().UTC().Format(time.RFC3339Nano)}
	chat := func() map[string]any {
		return map[string]any{"host": "workstation", "owner": alice, "title": "Ask about this", "agent": "requested", "msgs": []any{msg}}
	}
	if code, out := callAPI(t, h, "PUT", "/api/a/"+id+"/d/_chats/s1", alice, "", chat()); code != http.StatusOK {
		t.Fatalf("starting a chat answered %d: %s", code, out)
	}
	thread := "thread:delegated-task:command%3Amcp%3A" + strings.Repeat("x", 200)
	delivered := chat()
	delivered["thread"], delivered["agent"] = thread, "delivered"
	code, out := callAPI(t, h, "PUT", "/api/a/"+id+"/d/_chats/s1", alice, actor, delivered)
	if code != http.StatusOK {
		t.Fatalf("the node recording a %d-character delegated thread answered %d: %s", len(thread), code, out)
	}
	if _, docs := listedChats(t, h, id, alice); len(docs) != 1 || !strings.Contains(string(docs[0].Data), thread) {
		t.Errorf("the chat does not hold the thread it was opened in: %v", docs)
	}
	// Anything that is not one plain name is still refused.
	for _, bad := range []string{"thread:../etc", "-flag", "two words", strings.Repeat("x", 257)} {
		next := chat()
		next["thread"], next["agent"] = bad, "delivered"
		if code, _ := callAPI(t, h, "PUT", "/api/a/"+id+"/d/_chats/s1", alice, actor, next); code != http.StatusBadRequest {
			t.Errorf("a chat recorded the thread %q: %d, want %d", bad, code, http.StatusBadRequest)
		}
	}
}
