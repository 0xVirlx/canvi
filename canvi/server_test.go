package main

// The reverse-proxy flags: serve only widens its socket when told to, and
// identity comes from the header it is told to believe. And the other half of
// the wiring: which thread a command says it is, and how a delivered comment
// reaches it.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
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
	if err := serve("", "0.0.0.0:0", "http://127.0.0.1:0", "", false, ""); err == nil {
		t.Fatal("serve accepted a non-loopback address without --trust-proxy")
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
