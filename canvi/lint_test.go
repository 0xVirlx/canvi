package main

// What the validator finds: the things that will not work, and the things that
// work and do not read.

import (
	"strings"
	"testing"
)

// cleanCanvas is a small canvas that is entirely in order: two artboards that
// link to each other, an image that is there, and a full palette.
func cleanCanvas() map[string][]byte {
	return map[string][]byte{
		"project/canvas.json": []byte(`{
  "title": "Onboarding",
  "boards": {
    "Home.html": {"x": 0, "y": 0, "w": 390, "h": 844, "title": "Home", "frame": "iphone"},
    "Detail.html": {"x": 470, "y": 0, "w": 390, "h": 844, "title": "Detail", "frame": "iphone"}
  },
  "order": ["Home.html", "Detail.html"],
  "notes": {"n1": {"x": 0, "y": -240, "text": "Onboarding", "kind": "title1"}}
}`),
		"project/Home.html": []byte(`<style>:host { background: var(--bg, #fff) }</style>
<div style="font-size: 18px"><a href="Detail.html">Next</a><img src="img/photo.png" alt=""></div>`),
		"project/Detail.html":   []byte(`<div style="font-size: 16px"><a href="Home.html">Back</a></div>`),
		"project/img/photo.png": nil, // an image: only ever asked whether it is there
		"project/tokens.css": []byte(`:host {
  --bg: #ffffff;
  --fg: #111111;
  --surface: #f4f4f2;
  --muted: #666666;
  --accent: #e11d48;
  --on-accent: #ffffff;
  --border: #e5e5e3;
  --radius: 4px;
  --font-body: Inter, system-ui, sans-serif;
  --font-display: Inter, Helvetica, sans-serif;
}`),
	}
}

// lintOne checks a canvas and says whether it reported this, at this severity.
func lintOne(t *testing.T, files map[string][]byte, kind, severity, file, contains string) {
	t.Helper()
	for _, is := range lintFiles(files, kind) {
		if is.Severity == severity && (file == "" || is.File == file) && strings.Contains(is.Message, contains) {
			return
		}
	}
	t.Errorf("no %s in %s about %q; the report was:\n%s", severity, file, contains, report(lintFiles(files, kind)))
}

func lintNone(t *testing.T, files map[string][]byte, kind, severity string) {
	t.Helper()
	for _, is := range lintFiles(files, kind) {
		if is.Severity == severity {
			t.Errorf("unexpected %s: %s: %s", is.Severity, is.File, is.Message)
		}
	}
}

func report(issues []LintIssue) string {
	if len(issues) == 0 {
		return "  (nothing)"
	}
	out := ""
	for _, is := range issues {
		out += "  " + strings.ToUpper(is.Severity) + " " + is.File + ": " + is.Message + "\n"
	}
	return out
}

func TestLintAcceptsACleanCanvas(t *testing.T) {
	if issues := lintFiles(cleanCanvas(), "design"); len(issues) != 0 {
		t.Fatalf("a clean canvas reported %d issues:\n%s", len(issues), report(issues))
	}
}

// A canvas is read the same whether it comes back from an artifact, under
// project/, or as a folder pulled out of one.
func TestLintReadsAFolderAsItLies(t *testing.T) {
	flat := map[string][]byte{}
	for p, b := range cleanCanvas() {
		flat[strings.TrimPrefix(p, "project/")] = b
	}
	if issues := lintFiles(flat, "design"); len(issues) != 0 {
		t.Fatalf("a folder at its root reported %d issues:\n%s", len(issues), report(issues))
	}
	if got := artboardCount(flat); got != 2 {
		t.Errorf("artboardCount = %d, want 2", got)
	}
}

func TestLintCatchesABrokenCanvas(t *testing.T) {
	t.Run("no canvas.json", func(t *testing.T) {
		files := cleanCanvas()
		delete(files, "project/canvas.json")
		lintOne(t, files, "design", "error", "canvas.json", "missing")
	})
	t.Run("canvas.json is not JSON", func(t *testing.T) {
		files := cleanCanvas()
		files["project/canvas.json"] = []byte(`{"boards": {`)
		lintOne(t, files, "design", "error", "canvas.json", "not valid JSON")
	})
	t.Run("a board with no file", func(t *testing.T) {
		files := cleanCanvas()
		delete(files, "project/Detail.html")
		lintOne(t, files, "design", "error", "canvas.json", "Detail.html")
	})
	t.Run("a board that is empty", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Detail.html"] = []byte("  \n")
		lintOne(t, files, "design", "error", "Detail.html", "empty")
	})
	t.Run("order names something boards does not", func(t *testing.T) {
		files := cleanCanvas()
		files["project/canvas.json"] = []byte(`{"boards": {"Home.html": {"x":0,"y":0,"w":390,"h":844}}, "order": ["Home.html", "Gone.html"]}`)
		lintOne(t, files, "design", "error", "canvas.json", "Gone.html")
	})
}

func TestLintCatchesWhatWillNotRun(t *testing.T) {
	t.Run("a script", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<div><SCRIPT>alert(1)</SCRIPT></div>`)
		lintOne(t, files, "design", "error", "Home.html", "<script>")
	})
	t.Run("an image that is not there", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<img src="img/missing.png" alt="">`)
		lintOne(t, files, "design", "error", "Home.html", "img/missing.png")
	})
	t.Run("a link to an artboard that is not there", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<a href="Checkout.html">Pay</a>`)
		lintOne(t, files, "design", "error", "Home.html", "Checkout.html")
	})
	t.Run("a resource from outside", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<img src="https://evil.example/a.png" alt="">`)
		lintOne(t, files, "design", "error", "Home.html", "evil.example")
	})
	t.Run("a stylesheet from an unknown CDN", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<link rel="stylesheet" href="https://cdn.example/a.css">`)
		lintOne(t, files, "design", "error", "Home.html", "cdn.example")
	})
	t.Run("a background image from outside", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<div style="background: url('https://evil.example/bg.png')"></div>`)
		lintOne(t, files, "design", "error", "Home.html", "evil.example")
	})
}

// What is allowed stays allowed: the web fonts, the script CDNs, a data URI,
// and — importantly — an <a> to another site, which is navigation and not a
// resource the page loads.
func TestLintAllowsWhatThePolicyAllows(t *testing.T) {
	files := cleanCanvas()
	files["project/Home.html"] = []byte(`<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter">
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/x/x.css">
<a href="https://example.com/blog">Read the post</a>
<img src="data:image/svg+xml,%3Csvg%3E" alt="">
<img src="img/photo.png" alt="">
<div style="background: url(https://unpkg.com/a.png)"></div>`)
	lintNone(t, files, "design", "error")
}

func TestLintWarnsAboutSlidesAndPalettes(t *testing.T) {
	slide := func(font string) map[string][]byte {
		return map[string][]byte{
			"project/canvas.json": []byte(`{"title":"Deck","boards":{"01.html":{"x":0,"y":0,"w":1280,"h":720},"02.html":{"x":1360,"y":0,"w":1280,"h":720}},"order":["01.html","02.html"]}`),
			"project/01.html":     []byte(`<h1 style="font-size: ` + font + `">Title</h1>`),
			"project/02.html":     []byte(`<p style="font-size: 32px">Body</p>`),
		}
	}
	t.Run("type under 24px on a slide", func(t *testing.T) {
		lintOne(t, slide("14px"), "slides", "warning", "01.html", "under 24px")
	})
	t.Run("a deck recognised by its 1280x720 artboards", func(t *testing.T) {
		lintOne(t, slide("0.6rem"), "", "warning", "01.html", "under 24px")
	})
	t.Run("a slide set at 24px or larger", func(t *testing.T) {
		lintNone(t, slide("24px"), "slides", "warning")
	})
	t.Run("a design canvas has no type floor", func(t *testing.T) {
		files := cleanCanvas()
		files["project/Home.html"] = []byte(`<p style="font-size: 9px">Fine print</p>`)
		lintNone(t, files, "design", "warning")
	})
	t.Run("a palette missing a variable", func(t *testing.T) {
		files := cleanCanvas()
		files["project/tokens.css"] = []byte(":host { --bg: #ffffff; --fg: #111111; }")
		lintOne(t, files, "design", "warning", "tokens.css", "--accent")
	})
	t.Run("text and background too close to read", func(t *testing.T) {
		files := cleanCanvas()
		files["project/tokens.css"] = []byte(`:host {
  --bg: #ffffff; --fg: #f7f7f7; --surface: #f4f4f2; --muted: #666666; --accent: #e11d48;
  --on-accent: #ffffff; --border: #e5e5e3; --radius: 4px; --font-body: Inter; --font-display: Inter;
}`)
		lintOne(t, files, "design", "warning", "tokens.css", "apart")
	})
	t.Run("a palette that could not be measured", func(t *testing.T) {
		files := cleanCanvas()
		files["project/tokens.css"] = []byte(`:host {
  --bg: white; --fg: var(--ink); --surface: #f4f4f2; --muted: #666666; --accent: #e11d48;
  --on-accent: #ffffff; --border: #e5e5e3; --radius: 4px; --font-body: Inter; --font-display: Inter;
}`)
		lintNone(t, files, "design", "warning") // no hex, so no opinion
	})
}

// WCAG's relative luminance, and the ratio that follows from it: black on white
// is the whole range, and a colour against itself is none of it.
func TestContrastRatio(t *testing.T) {
	cases := []struct {
		a, b string
		want float64
	}{
		{"#000000", "#ffffff", 21},
		{"#ffffff", "#000000", 21},
		{"#ffffff", "#ffffff", 1},
		{"#111111", "#ffffff", 18.9},
	}
	for _, c := range cases {
		if got := contrastRatio(c.a, c.b); got < c.want-0.1 || got > c.want+0.1 {
			t.Errorf("contrastRatio(%s, %s) = %.2f, want about %.2f", c.a, c.b, got, c.want)
		}
	}
}

// The report is stable: errors first, then one file at a time, so two runs over
// the same files say the same thing in the same order.
func TestLintReportsInAStableOrder(t *testing.T) {
	files := cleanCanvas()
	files["project/canvas.json"] = []byte(`{"boards": {"Home.html": {"x":0,"y":0,"w":390,"h":844}, "Gone.html": {"x":470,"y":0,"w":390,"h":844}}, "order": ["Home.html"]}`)
	files["project/Detail.html"] = []byte(`<script></script>`)
	issues := lintFiles(files, "design")
	if len(issues) < 2 {
		t.Fatalf("expected at least two issues, got %d", len(issues))
	}
	if issues[0].Severity != "error" {
		t.Errorf("the report starts with a %s", issues[0].Severity)
	}
	again := lintFiles(files, "design")
	for i := range issues {
		if issues[i] != again[i] {
			t.Fatalf("issue %d differs between two runs: %+v then %+v", i, issues[i], again[i])
		}
	}
}
