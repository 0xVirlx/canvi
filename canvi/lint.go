package main

// The validator behind `canvi lint`: the checks a person would make by opening
// the canvas in Play, made on the files instead. It reads what an artifact
// holds — canvas.json and the artboards under project/ — and says what is
// wrong in terms of the file to change.
//
// An error is something that will not work: a canvas with no index, an artboard
// named in it that is not there, a script that will not run, a resource that
// only a machine with a network could load. A warning is something that works
// and does not read: type too small for a slide, a palette missing a variable,
// two colours that do not contrast.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// LintIssue is one thing to fix, in the file it is in.
type LintIssue struct {
	Severity string `json:"severity"` // "error" or "warning"
	File     string `json:"file"`
	Message  string `json:"message"`
}

// baseTokens are the ten custom properties a design canvas or a deck carries in
// project/tokens.css, and the only names an artboard may read.
var baseTokens = []string{"--bg", "--fg", "--surface", "--muted", "--accent", "--on-accent", "--border", "--radius", "--font-body", "--font-display"}

// externalHosts are the only places a page may load a resource from, and they
// are the ones the content policy in server.go allows: web fonts and the script
// CDNs. A link elsewhere is navigation, which a person chooses to follow.
var externalHosts = []string{
	"fonts.googleapis.com", "fonts.gstatic.com",
	"cdnjs.cloudflare.com", "cdn.jsdelivr.net", "unpkg.com", "cdn.tailwindcss.com", "code.jquery.com",
	"www.youtube-nocookie.com", "player.vimeo.com",
}

var (
	scriptRe   = regexp.MustCompile(`(?i)<script`)
	srcRe      = regexp.MustCompile(`(?im)(?:^|[\s"'])src\s*=\s*["']([^"']+)["']`) // and not data-src
	linkTagRe  = regexp.MustCompile(`(?i)<link\b[^>]*>`)
	imgTagRe   = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	aTagRe     = regexp.MustCompile(`(?i)<a\b[^>]*>`)
	hrefRe     = regexp.MustCompile(`(?im)(?:^|[\s"'])href\s*=\s*["']([^"']*)["']`) // and not xlink:href
	cssURLRe   = regexp.MustCompile(`(?i)url\(\s*["']?([^"')]*)`)
	fontSizeRe = regexp.MustCompile(`(?i)font-size\s*:\s*([0-9]*\.?[0-9]+)\s*(px|pt|rem|em)?`)
	tokenRe    = regexp.MustCompile(`(--[A-Za-z0-9-]+)\s*:\s*([^;\n}]+)`)
	schemeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// canvasFile is the part of project/canvas.json the checks read. Everything
// else in it — notes, and any key a later version adds — is left alone.
type canvasFile struct {
	Title  string                     `json:"title"`
	Boards map[string]canvasBoard     `json:"boards"`
	Order  []string                   `json:"order"`
	Notes  map[string]json.RawMessage `json:"notes"`
}

type canvasBoard struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Title string  `json:"title"`
	Frame string  `json:"frame"`
}

// lintFiles checks the files of one canvas: an artifact's, keyed as project/...,
// or a folder pulled out of one, keyed as it lies. kind is the artifact's type
// when it is known; a deck is also recognised by its 1280×720 artboards.
func lintFiles(files map[string][]byte, kind string) []LintIssue {
	view := lintView(files)
	out := &issueList{}
	raw, has := view["canvas.json"]
	if !has {
		out.add("error", "canvas.json", "missing: a canvas is a project/canvas.json and the artboards it names")
		return out.sorted()
	}
	var cv canvasFile
	if err := json.Unmarshal(raw, &cv); err != nil {
		out.add("error", "canvas.json", "not valid JSON: "+err.Error())
		return out.sorted()
	}
	slides := kind == "slides"
	names := make([]string, 0, len(cv.Boards))
	for name, b := range cv.Boards {
		names = append(names, name)
		if kind == "" && b.W == 1280 && b.H == 720 {
			slides = true
		}
	}
	sort.Strings(names)
	for _, name := range names {
		b, has := view[name]
		if !has {
			out.add("error", "canvas.json", "boards names "+name+", but there is no "+name)
			continue
		}
		if len(bytes.TrimSpace(b)) == 0 {
			out.add("error", name, "the artboard is empty")
		}
	}
	for _, name := range cv.Order {
		if _, has := cv.Boards[name]; !has {
			out.add("error", "canvas.json", "order lists "+name+", which is not in boards")
		}
	}
	for _, name := range sortedNames(view) {
		if !isHTML(name) {
			continue
		}
		text := string(view[name])
		if scriptRe.MatchString(text) {
			out.add("error", name, "contains <script>: artboards are static, so it never runs")
		}
		for _, ref := range loadedFrom(text) {
			if !externalAllowed(ref) {
				out.add("error", name, "loads "+ref+": Canvi allows web fonts and the script CDNs, and nothing else from outside")
			}
		}
		for _, src := range imgSrcs(text) {
			if absolute(src) {
				out.add("error", name, "image "+src+" is remote: Canvi's CSP blocks remote images; put it under project/img/ or inline it")
				continue
			}
			p := resolveRef(name, src)
			if p == "" {
				continue
			}
			if _, has := view[p]; !has {
				where := ""
				if p != src {
					where = " (expected " + p + ")"
				}
				out.add("error", name, "image "+src+" is not there"+where)
			}
		}
		for _, href := range boardLinks(text) {
			p := resolveRef(name, href)
			if p == "" {
				continue
			}
			if _, inBoards := cv.Boards[p]; inBoards {
				continue
			}
			if _, has := view[p]; !has {
				out.add("error", name, "links to "+href+", but there is no such artboard")
			}
		}
		if slides {
			if size, count := smallestType(text); count > 0 && size < 24 {
				out.add("warning", name, fmt.Sprintf("text set at %gpx in %d place(s): nothing on a slide goes under 24px", size, count))
			}
		}
	}
	if css, has := view["tokens.css"]; has {
		checkTokens(out, string(css))
	}
	return out.sorted()
}

// checkTokens reads project/tokens.css: every base variable present, and a
// palette whose text can be read against its background.
func checkTokens(out *issueList, css string) {
	declared := parseTokens(css)
	missing := []string{}
	for _, name := range baseTokens {
		if _, has := declared[name]; !has {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		out.add("warning", "tokens.css", "missing "+strings.Join(missing, ", "))
	}
	bg, okBG := hexColor(declared["--bg"])
	fg, okFG := hexColor(declared["--fg"])
	if !okBG || !okFG {
		return // not a plain colour: nothing to measure
	}
	if r := contrastRatio(bg, fg); r < 3.0 {
		out.add("warning", "tokens.css", fmt.Sprintf("--bg and --fg are only %.1f:1 apart, under the 3.0 a canvas needs to stay readable", r))
	}
}

// lintView addresses a canvas' files by their name inside project/. An artifact
// keeps them under project/; a folder pulled with `canvi get --dir` has them at
// its root, and both read the same here.
func lintView(files map[string][]byte) map[string][]byte {
	prefixed := false
	for p := range files {
		if strings.HasPrefix(p, "project/") {
			prefixed = true
			break
		}
	}
	out := map[string][]byte{}
	for p, b := range files {
		rel, under := strings.CutPrefix(p, "project/")
		if prefixed && !under {
			continue
		}
		if prefixed {
			out[rel] = b
		} else {
			out[p] = b
		}
	}
	return out
}

// artboardCount says how many artboards a canvas lays out, for the summary.
func artboardCount(files map[string][]byte) int {
	var cv canvasFile
	if json.Unmarshal(lintView(files)["canvas.json"], &cv) != nil {
		return 0
	}
	return len(cv.Boards)
}

type issueList struct {
	seen   map[string]bool
	issues []LintIssue
}

func (l *issueList) add(severity, file, msg string) {
	key := severity + "\x00" + file + "\x00" + msg
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	if l.seen[key] {
		return
	}
	l.seen[key] = true
	l.issues = append(l.issues, LintIssue{Severity: severity, File: file, Message: msg})
}

// sorted puts the errors first, then one file at a time: the same files always
// report in the same order.
func (l *issueList) sorted() []LintIssue {
	sort.SliceStable(l.issues, func(i, j int) bool {
		a, b := l.issues[i], l.issues[j]
		if a.Severity != b.Severity {
			return a.Severity == "error"
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Message < b.Message
	})
	return l.issues
}

func sortedNames(files map[string][]byte) []string {
	out := make([]string, 0, len(files))
	for p := range files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func isHTML(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".html", ".htm":
		return true
	}
	return false
}

// loadedFrom is every address an artboard loads rather than links to: src on
// any tag, the href of a <link>, and url() in a style. An <a href> is not here:
// that is where a person chooses to go next.
func loadedFrom(text string) []string {
	var out []string
	add := func(v string) {
		if absolute(v) {
			out = append(out, v)
		}
	}
	for _, m := range srcRe.FindAllStringSubmatch(text, -1) {
		add(strings.TrimSpace(m[1]))
	}
	for _, tag := range linkTagRe.FindAllString(text, -1) {
		if h := hrefRe.FindStringSubmatch(tag); h != nil {
			add(strings.TrimSpace(h[1]))
		}
	}
	for _, m := range cssURLRe.FindAllStringSubmatch(text, -1) {
		add(strings.TrimSpace(m[1]))
	}
	return out
}

func imgSrcs(text string) []string {
	out := []string{}
	for _, tag := range imgTagRe.FindAllString(text, -1) {
		if s := srcRe.FindStringSubmatch(tag); s != nil {
			out = append(out, strings.TrimSpace(s[1]))
		}
	}
	return out
}

// boardLinks is the href of every <a>, kept only where it names another page of
// the same canvas: an outside link, or one that scrolls, is navigation.
func boardLinks(text string) []string {
	out := []string{}
	for _, tag := range aTagRe.FindAllString(text, -1) {
		h := hrefRe.FindStringSubmatch(tag)
		if h == nil {
			continue
		}
		v := strings.TrimSpace(h[1])
		if v == "" || absolute(v) || strings.HasPrefix(v, "#") || strings.HasPrefix(v, "/") {
			continue
		}
		file := strings.SplitN(strings.SplitN(v, "#", 2)[0], "?", 2)[0]
		if !isHTML(file) {
			continue
		}
		out = append(out, v)
	}
	return out
}

// resolveRef turns what an artboard says into the name of a file in the canvas,
// from the folder that artboard is in. Empty means "not a local reference".
func resolveRef(from, ref string) string {
	ref = strings.SplitN(ref, "#", 2)[0]
	ref = strings.SplitN(ref, "?", 2)[0]
	// A scheme means it is not a file of this canvas: http, but also data: and
	// blob:, which a page carries inside itself.
	if ref == "" || schemeRe.MatchString(ref) || strings.HasPrefix(ref, "/") {
		return ""
	}
	dir := path.Dir(from)
	joined := ref
	if dir != "." {
		joined = dir + "/" + ref
	}
	clean := path.Clean(joined)
	if clean == "." || strings.HasPrefix(clean, "../") {
		return "" // outside the canvas: not ours to check
	}
	return clean
}

func absolute(v string) bool {
	return strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "//")
}

// externalAllowed says whether a resource may be loaded from outside: a data
// URI is the page's own, and an address must be one of the hosts the content
// policy allows.
func externalAllowed(ref string) bool {
	if !absolute(ref) {
		return true
	}
	if strings.HasPrefix(ref, "//") {
		ref = "https:" + ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	for _, allowed := range externalHosts {
		if host == allowed {
			return true
		}
	}
	return false
}

// smallestType is the smallest font size an artboard sets, in pixels, and how
// many places set it: a slide that reads from across a room has a floor.
func smallestType(text string) (size float64, count int) {
	for _, m := range fontSizeRe.FindAllStringSubmatch(text, -1) {
		if px, ok := typeSize(m[1], m[2]); ok && (size == 0 || px < size) {
			size = px
		}
	}
	if size == 0 {
		return 0, 0
	}
	for _, m := range fontSizeRe.FindAllStringSubmatch(text, -1) {
		if px, ok := typeSize(m[1], m[2]); ok && px == size {
			count++
		}
	}
	return size, count
}

// typeSize turns a declared size into pixels, and says whether it can: a size
// with no unit says nothing, so it is not measured.
func typeSize(v, unit string) (float64, bool) {
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	switch strings.ToLower(unit) {
	case "px":
		return n, true
	case "pt":
		return n * 4 / 3, true
	case "rem", "em":
		return n * 16, true
	}
	return 0, false
}

// parseTokens is the declarations of a tokens.css, by name.
func parseTokens(css string) map[string]string {
	out := map[string]string{}
	for _, m := range tokenRe.FindAllStringSubmatch(css, -1) {
		out[m[1]] = strings.TrimSpace(m[2])
	}
	return out
}

func hexColor(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if len(v) != 7 || v[0] != '#' {
		return "", false
	}
	if _, err := strconv.ParseUint(v[1:], 16, 32); err != nil {
		return "", false
	}
	return v, true
}

// contrastRatio is WCAG's, between two colours: how far apart they are to read.
func contrastRatio(a, b string) float64 {
	la, okA := luminance(a)
	lb, okB := luminance(b)
	if !okA || !okB {
		return 21
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) (float64, bool) {
	hex, ok := hexColor(hex)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, false
	}
	channel := func(v uint64) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(n>>16&0xff) + 0.7152*channel(n>>8&0xff) + 0.0722*channel(n&0xff), true
}

// ---- the command

// lintCommand is `canvi lint <dir|id>`: a folder on this machine, or the files
// of an artifact read back from the server.
func lintCommand(arg string) {
	files, kind, err := lintSource(arg)
	if err != nil {
		die("%v", err)
	}
	issues := lintFiles(files, kind)
	errors, warnings := 0, 0
	for _, is := range issues {
		if is.Severity == "error" {
			errors++
			fmt.Printf("ERROR %s: %s\n", is.File, is.Message)
		} else {
			warnings++
			fmt.Printf("WARN  %s: %s\n", is.File, is.Message)
		}
	}
	summary := fmt.Sprintf("%d artboards checked, %d errors, %d warnings", artboardCount(files), errors, warnings)
	if errors > 0 {
		fmt.Println("not ok: " + summary)
		os.Exit(1)
	}
	fmt.Println("ok: " + summary)
}

// lintSource is the files to check. A folder here is read as it lies; a name
// that is not one is an artifact, and its files are fetched at its head.
func lintSource(arg string) (map[string][]byte, string, error) {
	if st, err := os.Stat(arg); err == nil {
		if !st.IsDir() {
			return nil, "", fmt.Errorf("lint wants a folder or an artifact id, and %s is a file", arg)
		}
		return readLintDir(arg)
	}
	if serverURL() == "" {
		return nil, "", fmt.Errorf("%s is not a folder here, and no server is configured to look an artifact up on", arg)
	}
	c := newClient()
	var a view
	if err := c.do("GET", "/api/a/"+arg, nil, &a); err != nil {
		if e, ok := err.(*apiErr); ok && e.code == http.StatusNotFound {
			return nil, "", fmt.Errorf("%s is neither a folder here nor an artifact on %s", arg, c.url)
		}
		return nil, "", err
	}
	files := map[string][]byte{}
	version := "?v=" + strconv.Itoa(a.Head)
	for p := range a.Files {
		if textFile(p) {
			var b []byte
			if err := c.do("GET", "/api/a/"+arg+"/f/"+p+version, nil, &b); err != nil {
				return nil, "", err
			}
			files[p] = b
			continue
		}
		files[p] = nil // named and not read: what a check for a missing file needs
	}
	return files, a.Type, nil
}

// readLintDir reads a folder written for publishing. Only the files a check
// looks inside are read; an image is only ever asked whether it is there.
func readLintDir(dir string) (map[string][]byte, string, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if err == nil && d.IsDir() && p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir // .git and the like hold no artboard
			}
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !textFile(name) {
			files[name] = nil
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[name] = b
		return nil
	})
	return files, "", err
}

func textFile(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".html", ".htm", ".css", ".json", ".md", ".txt":
		return true
	}
	return false
}
