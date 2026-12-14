package main

// The catalogue the server carries, and what a new artifact starts as: a
// template, a style and a brief, checked against the embedded files before
// anything is created.

import (
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
)

// catalogServer is a server built the way serve builds one — the built-in types
// seeded, identity from a proxy's header — so a create here takes the same path
// a real one does.
func catalogServer(t *testing.T) (*Server, http.Handler) {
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
	if err := sv.seedTypes(); err != nil {
		t.Fatalf("seeding the built-in types: %v", err)
	}
	return sv, sv.Handler()
}

// created is one POST /api/a: the code, and what the server said.
type created struct {
	code int
	out  struct {
		Artifact     view
		Instructions string
	}
}

func create(t *testing.T, h http.Handler, body map[string]any) created {
	t.Helper()
	c := created{}
	code, out := callAPI(t, h, "POST", "/api/a", "alice@example.com", "", body)
	c.code = code
	if code == http.StatusOK {
		if err := json.Unmarshal(out, &c.out); err != nil {
			t.Fatalf("the answer to %v is not JSON: %v: %s", body, err, out)
		}
	}
	return c
}

// headFiles is the artifact at its head: the files, and the version they came
// from, so a test can see what a create actually wrote.
func headFiles(t *testing.T, sv *Server, id string) (map[string]File, *Version) {
	t.Helper()
	m, err := sv.st.Meta(id)
	if err != nil {
		t.Fatalf("reading %s: %v", id, err)
	}
	files, _, err := sv.st.Files(id, m.Head)
	if err != nil {
		t.Fatalf("reading the files of %s at v%d: %v", id, m.Head, err)
	}
	v, err := sv.st.Version(id, m.Head)
	if err != nil {
		t.Fatalf("reading v%d of %s: %v", m.Head, id, err)
	}
	return files, v
}

func blob(t *testing.T, sv *Server, files map[string]File, name string) string {
	t.Helper()
	f, has := files[name]
	if !has {
		t.Fatalf("%s is not among the artifact's files: %v", name, names(files))
	}
	b, err := readBlob(sv, f.Hash)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return b
}

func readBlob(sv *Server, hash string) (string, error) {
	b, err := os.ReadFile(sv.st.BlobPath(hash))
	return string(b), err
}

// mustAssets is a file the server carries inside itself.
func mustAssets(t *testing.T, name string) []byte {
	t.Helper()
	b, err := assets.ReadFile(name)
	if err != nil {
		t.Fatalf("reading the embedded %s: %v", name, err)
	}
	return b
}

// ---- the catalogue itself

func TestCatalogCarriesEveryStartingPoint(t *testing.T) {
	cat := loadCatalog()
	if len(cat.Templates) != 6 {
		t.Fatalf("the catalogue holds %d templates, want 6: %v", len(cat.Templates), cat.Templates)
	}
	if len(cat.Styles) != 6 {
		t.Fatalf("the catalogue holds %d styles, want 6: %v", len(cat.Styles), cat.Styles)
	}
	wantTemplates := map[string]string{"dashboard": "design", "deck": "slides", "landing": "design", "mobile-app": "design", "portfolio": "design", "report": "design"}
	for _, tm := range cat.Templates {
		if want, known := wantTemplates[tm.ID]; !known || want != tm.Type {
			t.Errorf("template %q is a %q, want %v", tm.ID, tm.Type, wantTemplates)
		}
		if !validID(tm.ID) {
			t.Errorf("template id %q is not a plain name", tm.ID)
		}
		if tm.Name == "" || tm.Summary == "" {
			t.Errorf("template %q has no name or no summary: %+v", tm.ID, tm)
		}
		if _, has := findStyle(tm.DefaultStyle); !has {
			t.Errorf("template %q defaults to style %q, which is not in the catalogue", tm.ID, tm.DefaultStyle)
		}
	}
	for i := 1; i < len(cat.Templates); i++ {
		if cat.Templates[i-1].ID >= cat.Templates[i].ID {
			t.Errorf("templates are not in id order: %q then %q", cat.Templates[i-1].ID, cat.Templates[i].ID)
		}
	}
	for i := 1; i < len(cat.Styles); i++ {
		if cat.Styles[i-1].ID >= cat.Styles[i].ID {
			t.Errorf("styles are not in id order: %q then %q", cat.Styles[i-1].ID, cat.Styles[i].ID)
		}
	}
	for _, s := range cat.Styles {
		if s.Name == "" || s.Summary == "" || s.BG == "" || s.FG == "" || s.Accent == "" {
			t.Errorf("style %q is incomplete: %+v", s.ID, s)
		}
	}
}

// An id from a request is only ever one that is in the catalogue: no path, no
// relative step, nothing that was not listed.
func TestCatalogRefusesNamesOutsideIt(t *testing.T) {
	for _, id := range []string{"", "nope", "../swiss", "landing/../landing", "./swiss", "..", ".", "/etc/passwd", "swiss/", "swiss\x00"} {
		if _, has := findTemplate(id); has {
			t.Errorf("findTemplate(%q) found a template", id)
		}
		if _, has := findStyle(id); has {
			t.Errorf("findStyle(%q) found a style", id)
		}
	}
	if _, has := findStyle("brutalist"); !has {
		t.Error("findStyle(\"brutalist\") did not find the style it is named after")
	}
	if _, has := findTemplate("mobile-app"); !has {
		t.Error("findTemplate(\"mobile-app\") did not find the template it is named after")
	}
}

// Every template is a canvas that passes its own validator: the starting points
// are the examples an agent copies, so they cannot be the ones with errors.
func TestEveryTemplateLintsClean(t *testing.T) {
	for _, tm := range loadCatalog().Templates {
		t.Run(tm.ID, func(t *testing.T) {
			typ, files, err := buildSeedFiles(tm.Type, "A canvas", tm.ID, tm.DefaultStyle, "")
			if err != nil {
				t.Fatalf("seeding from %s: %v", tm.ID, err)
			}
			if typ != tm.Type {
				t.Fatalf("seeded a %q, want %q", typ, tm.Type)
			}
			errors := 0
			for _, is := range lintFiles(files, typ) {
				if is.Severity == "error" {
					errors++
					t.Errorf("%s: %s", is.File, is.Message)
				}
			}
			if errors != 0 {
				t.Fatalf("template %s has %d errors", tm.ID, errors)
			}
			for _, want := range []string{"project/canvas.json", "project/tokens.css", "project/DESIGN.md"} {
				if _, has := files[want]; !has {
					t.Errorf("template %s seeded without %s", tm.ID, want)
				}
			}
		})
	}
}

func TestBuildSeedFilesIsTheClassicCreateWhenNothingIsNamed(t *testing.T) {
	typ, files, err := buildSeedFiles("doc", "Notes", "", "", "")
	if err != nil {
		t.Fatalf("building the classic create: %v", err)
	}
	if typ != "doc" || files != nil {
		t.Fatalf("nothing named gave (%q, %v files), want (\"doc\", none)", typ, len(files))
	}
	if typ, files, err = buildSeedFiles("", "Notes", "", "", ""); typ != "" || files != nil || err != nil {
		t.Fatalf("an empty create gave (%q, %v files, %v), want nothing at all", typ, len(files), err)
	}
}

// ---- what a create writes

// With no name given at all, create is what it always was: an artifact with no
// version, no files and no type, ready for a publish.
func TestCreateWithNothingNamedIsUnchanged(t *testing.T) {
	_, h := catalogServer(t)
	made := create(t, h, map[string]any{"title": "Notes"})
	if made.code != http.StatusOK {
		t.Fatalf("creating an empty artifact answered %d", made.code)
	}
	if made.out.Artifact.Head != 0 {
		t.Errorf("an empty create came out at v%d, want v0", made.out.Artifact.Head)
	}
	if made.out.Artifact.Type != "" {
		t.Errorf("an empty create came out as %q, want no type", made.out.Artifact.Type)
	}
	if made.out.Instructions != "" {
		t.Errorf("an empty create returned instructions: %q", made.out.Instructions)
	}
}

// A template names its own type, brings its artboards and its canvas.json,
// and — because it was drawn in one — its palette. All of it in v1.
func TestCreateFromTemplateInfersTheTypeAndItsFiles(t *testing.T) {
	sv, h := catalogServer(t)
	made := create(t, h, map[string]any{"title": "Larder", "template": "mobile-app"})
	if made.code != http.StatusOK {
		t.Fatalf("creating from mobile-app answered %d", made.code)
	}
	a := made.out.Artifact
	if a.Type != "design" {
		t.Fatalf("the artifact is a %q, want design (the template's type)", a.Type)
	}
	if a.Head != 1 {
		t.Fatalf("the artifact is at v%d, want v1: it is born with its files", a.Head)
	}
	if made.out.Instructions == "" {
		t.Error("a design artifact came back with no instructions")
	}
	files, v := headFiles(t, sv, a.ID)
	if v.Base != "design@0" {
		t.Errorf("v1 is layered on %q, want design@0", v.Base)
	}
	for _, want := range []string{"project/canvas.json", "project/Home.html", "project/Detail.html", "project/Profile.html", "project/tokens.css", "project/DESIGN.md"} {
		if _, has := files[want]; !has {
			t.Errorf("v1 has no %s: %v", want, names(files))
		}
	}
	// The template's own layout survives the renaming: boards, order and notes.
	var cv canvasFile
	if err := json.Unmarshal([]byte(blob(t, sv, files, "project/canvas.json")), &cv); err != nil {
		t.Fatalf("the seeded canvas.json is not JSON: %v", err)
	}
	if cv.Title != "Larder" {
		t.Errorf("canvas.json says %q, want the title it was created with", cv.Title)
	}
	if len(cv.Boards) != 3 || len(cv.Order) != 3 {
		t.Errorf("the template's layout was lost: %d boards, %d in order", len(cv.Boards), len(cv.Order))
	}
	if len(cv.Notes) != 2 {
		t.Errorf("the template's notes were lost: %d", len(cv.Notes))
	}
	// The template's default style is the one it is painted in.
	want := string(mustAssets(t, "design-systems/organic/tokens.css"))
	if got := blob(t, sv, files, "project/tokens.css"); got != want {
		t.Errorf("project/tokens.css is not the organic palette")
	}
}

// A deck is a slides artifact, and its artboards are the slides.
func TestCreateFromDeckInfersSlides(t *testing.T) {
	sv, h := catalogServer(t)
	made := create(t, h, map[string]any{"title": "Q3 review", "template": "deck"})
	if made.code != http.StatusOK {
		t.Fatalf("creating from deck answered %d", made.code)
	}
	a := made.out.Artifact
	if a.Type != "slides" {
		t.Fatalf("the artifact is a %q, want slides", a.Type)
	}
	files, v := headFiles(t, sv, a.ID)
	if v.Base != "slides@0" {
		t.Errorf("v1 is layered on %q, want slides@0", v.Base)
	}
	if _, has := files["project/01-Title.html"]; !has {
		t.Errorf("the deck's first slide is missing: %v", names(files))
	}
	var cv canvasFile
	if err := json.Unmarshal([]byte(blob(t, sv, files, "project/canvas.json")), &cv); err != nil {
		t.Fatalf("the seeded canvas.json is not JSON: %v", err)
	}
	if cv.Title != "Q3 review" {
		t.Errorf("canvas.json says %q, want \"Q3 review\"", cv.Title)
	}
}

// A style asked for by name beats the template's own, and a brief arrives as the
// file a design pass reads first.
func TestCreateFromTemplateStyleAndBrief(t *testing.T) {
	sv, h := catalogServer(t)
	made := create(t, h, map[string]any{
		"title": "Fathom", "template": "landing", "style": "brutalist", "brief": "Goal: launch",
	})
	if made.code != http.StatusOK {
		t.Fatalf("creating from landing, brutalist, with a brief answered %d", made.code)
	}
	a := made.out.Artifact
	if a.Type != "design" {
		t.Fatalf("the artifact is a %q, want design", a.Type)
	}
	files, _ := headFiles(t, sv, a.ID)
	var cv canvasFile
	if err := json.Unmarshal([]byte(blob(t, sv, files, "project/canvas.json")), &cv); err != nil {
		t.Fatalf("the seeded canvas.json is not JSON: %v", err)
	}
	if cv.Title != "Fathom" {
		t.Errorf("canvas.json says %q, want the title it was created with", cv.Title)
	}
	if _, has := cv.Boards["Hero.html"]; !has {
		t.Errorf("the landing template's boards are missing: %v", cv.Boards)
	}
	if got, want := blob(t, sv, files, "project/BRIEF.md"), "Goal: launch"; strings.TrimSpace(got) != want {
		t.Errorf("project/BRIEF.md says %q, want %q", got, want)
	}
	if got, want := blob(t, sv, files, "project/tokens.css"), string(mustAssets(t, "design-systems/brutalist/tokens.css")); got != want {
		t.Error("project/tokens.css is not the brutalist palette")
	}
	if got, want := blob(t, sv, files, "project/DESIGN.md"), string(mustAssets(t, "design-systems/brutalist/DESIGN.md")); got != want {
		t.Error("project/DESIGN.md is not the brutalist rules")
	}
	// The seeded canvas passes its own validator.
	for _, is := range lintFiles(contents(t, sv, files), "design") {
		if is.Severity == "error" {
			t.Errorf("the canvas it created does not lint: %s: %s", is.File, is.Message)
		}
	}
}

// A brief written as an object arrives as the Markdown a person reads.
func TestCreateFormatsABriefObject(t *testing.T) {
	sv, h := catalogServer(t)
	made := create(t, h, map[string]any{
		"title": "Onboarding", "type": "design",
		"brief": map[string]string{"goal": "Launch the beta", "audience": "Mobile teams", "notes": "Two directions"},
	})
	if made.code != http.StatusOK {
		t.Fatalf("creating with a brief object answered %d", made.code)
	}
	files, _ := headFiles(t, sv, made.out.Artifact.ID)
	want := "# Brief\n\n## Goal\nLaunch the beta\n\n## Audience\nMobile teams\n\n## Notes\nTwo directions\n"
	if got := blob(t, sv, files, "project/BRIEF.md"); got != want {
		t.Errorf("project/BRIEF.md is\n%q\nwant\n%q", got, want)
	}
	// No template named: still a canvas, with an index and no artboards.
	var cv canvasFile
	if err := json.Unmarshal([]byte(blob(t, sv, files, "project/canvas.json")), &cv); err != nil {
		t.Fatalf("the seeded canvas.json is not JSON: %v", err)
	}
	if cv.Title != "Onboarding" || len(cv.Boards) != 0 {
		t.Errorf("canvas.json is %+v, want a titled canvas with no artboards yet", cv)
	}
	for _, is := range lintFiles(contents(t, sv, files), "design") {
		if is.Severity == "error" {
			t.Errorf("the canvas it created does not lint: %s: %s", is.File, is.Message)
		}
	}
}

// A name that is not in the catalogue, a style on the wrong kind of artifact,
// and a relative step are all refused before anything is created: no artifact
// is left behind for someone to clean up.
func TestCreateRefusesWhatTheCatalogueDoesNotHave(t *testing.T) {
	sv, h := catalogServer(t)
	before := len(sv.st.List())
	cases := []struct {
		name string
		body map[string]any
	}{
		{"unknown template", map[string]any{"template": "nope"}},
		{"unknown style", map[string]any{"type": "design", "style": "nope"}},
		{"template traversal", map[string]any{"template": "../mobile-app"}},
		{"style traversal", map[string]any{"type": "design", "style": "../../design-systems/swiss"}},
		{"hybrid traversal", map[string]any{"template": "landing/../deck"}},
		{"template on a doc", map[string]any{"type": "doc", "template": "landing"}},
		{"style on a doc", map[string]any{"type": "doc", "style": "swiss"}},
		{"style on a sheet", map[string]any{"type": "sheet", "style": "swiss"}},
		{"style on a whiteboard", map[string]any{"type": "whiteboard", "style": "swiss"}},
		{"template on another type", map[string]any{"type": "slides", "template": "landing"}},
		{"brief that is neither", map[string]any{"type": "design", "brief": 42}},
	}
	for _, c := range cases {
		if code := create(t, h, c.body).code; code != http.StatusBadRequest {
			t.Errorf("%s answered %d, want %d", c.name, code, http.StatusBadRequest)
		}
		if after := len(sv.st.List()); after != before {
			t.Fatalf("%s left an artifact behind: %d artifacts, was %d", c.name, after, before)
		}
	}
	// And the same names, the right way round, do work.
	if code := create(t, h, map[string]any{"type": "design", "template": "landing", "style": "swiss"}).code; code != http.StatusOK {
		t.Errorf("landing with swiss answered %d, want %d", code, http.StatusOK)
	}
}

// GET /api/catalog is the list the CLI reads, over the same API everything else
// uses: an agent asks the server what it can start from.
func TestCatalogEndpoint(t *testing.T) {
	_, h := catalogServer(t)
	code, out := callAPI(t, h, "GET", "/api/catalog", "alice@example.com", "", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/catalog answered %d: %s", code, out)
	}
	var cat Catalog
	if err := json.Unmarshal(out, &cat); err != nil {
		t.Fatalf("the catalogue is not JSON: %v", err)
	}
	if len(cat.Templates) != 6 || len(cat.Styles) != 6 {
		t.Fatalf("the endpoint answered %d templates and %d styles, want 6 and 6", len(cat.Templates), len(cat.Styles))
	}
	if cat.Templates[0].ID != "dashboard" {
		t.Errorf("the first template is %q, want them in id order from dashboard", cat.Templates[0].ID)
	}
	for _, want := range []string{`"defaultStyle"`, `"summary"`, `"accent"`, `"templates"`, `"styles"`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("the endpoint's JSON has no %s: %s", want, out)
		}
	}
}

// contents is an artifact's files as bytes, the way the validator reads them.
func contents(t *testing.T, sv *Server, files map[string]File) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for p, f := range files {
		b, err := os.ReadFile(sv.st.BlobPath(f.Hash))
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		out[p] = b
	}
	return out
}

// names is a sorted list of file names, for a failure message that says what was
// there instead of what was not.
func names(files map[string]File) []string {
	out := make([]string, 0, len(files))
	for p := range files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
