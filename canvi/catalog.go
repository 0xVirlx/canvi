package main

// The catalogue the server carries inside itself: the starting points under
// templates/ and the design systems under design-systems/, read from the same
// embedded filesystem the shell is served from.
//
// A template is a set of artboards under project/, with the canvas.json that
// places them and the links between them. A style is a palette (tokens.css, ten
// custom properties) and a page of rules (DESIGN.md). Both are named by a plain
// id, and an id from a request is only ever one that is in here: the catalogue
// is the list, so no request can name a path and the embedded files are never
// read by a name a caller built.

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"
)

// TemplateMeta is templates/<id>/meta.json.
type TemplateMeta struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Type         string   `json:"type"` // the type of artifact it starts: design or slides
	Summary      string   `json:"summary"`
	DefaultStyle string   `json:"defaultStyle"` // the style it was drawn in
	Tags         []string `json:"tags,omitempty"`
}

// StyleMeta is design-systems/<id>/meta.json.
type StyleMeta struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	BG      string `json:"bg"`
	FG      string `json:"fg"`
	Surface string `json:"surface"`
	Accent  string `json:"accent"`
	Fonts   string `json:"fonts"`
}

// Catalog is what GET /api/catalog answers with, and what `canvi templates` and
// `canvi styles` list: both halves in a fixed order, by id.
type Catalog struct {
	Templates []TemplateMeta `json:"templates"`
	Styles    []StyleMeta    `json:"styles"`
}

// loadCatalog reads the two folders of meta.json files. An entry that does not
// parse, or whose id is not a plain name, is left out rather than guessed at.
func loadCatalog() Catalog {
	c := Catalog{Templates: []TemplateMeta{}, Styles: []StyleMeta{}}
	for _, d := range embeddedDirs("templates") {
		var t TemplateMeta
		if readMeta(path.Join("templates", d), &t) && validID(t.ID) && t.Type != "" {
			c.Templates = append(c.Templates, t)
		}
	}
	for _, d := range embeddedDirs("design-systems") {
		var s StyleMeta
		if readMeta(path.Join("design-systems", d), &s) && validID(s.ID) {
			c.Styles = append(c.Styles, s)
		}
	}
	sort.Slice(c.Templates, func(i, j int) bool { return c.Templates[i].ID < c.Templates[j].ID })
	sort.Slice(c.Styles, func(i, j int) bool { return c.Styles[i].ID < c.Styles[j].ID })
	return c
}

func findTemplate(id string) (TemplateMeta, bool) {
	if !validID(id) {
		return TemplateMeta{}, false
	}
	for _, t := range loadCatalog().Templates {
		if t.ID == id {
			return t, true
		}
	}
	return TemplateMeta{}, false
}

func findStyle(id string) (StyleMeta, bool) {
	if !validID(id) {
		return StyleMeta{}, false
	}
	for _, s := range loadCatalog().Styles {
		if s.ID == id {
			return s, true
		}
	}
	return StyleMeta{}, false
}

// validID is the only shape a template or style id may take: one plain segment,
// so what a request sends can never be a path out of the catalogue.
func validID(id string) bool {
	if id == "" || len(id) > 64 || strings.ContainsAny(id, `/\`) || strings.ContainsRune(id, 0) {
		return false
	}
	return segRe.MatchString(id) // and with that: no ".", no "..", no separators
}

// embeddedDirs lists the folder names directly under root.
func embeddedDirs(root string) []string {
	ents, err := assets.ReadDir(root)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// readMeta reads dir/meta.json into v, and says whether it was there and parsed.
func readMeta(dir string, v any) bool {
	b, err := assets.ReadFile(path.Join(dir, "meta.json"))
	return err == nil && json.Unmarshal(b, v) == nil
}

// readTree reads every file under an embedded folder, keyed by its path from
// the folder. A file that cannot be read is an error: a half-copied template is
// worse than a refused request.
func readTree(root string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(assets, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := assets.ReadFile(p)
		if err != nil {
			return err
		}
		out[strings.TrimPrefix(p, root+"/")] = b
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: %s holds no files", errInvalid, root)
	}
	return out, nil
}

// buildSeedFiles works out what a new artifact from a template, a style or a
// brief starts as. It is called before anything is written, so a name that is
// not in the catalogue is a refused request and not an empty artifact left
// behind.
//
// With nothing named it is the classic create: no type to add, no files.
// Otherwise resolvedType is the type the artifact gets (the template's, when
// none was given) and files are what it starts with, all under project/.
func buildSeedFiles(artType, title, templateID, styleID, briefText string) (resolvedType string, files map[string][]byte, err error) {
	templateID, styleID, briefText = strings.TrimSpace(templateID), strings.TrimSpace(styleID), strings.TrimSpace(briefText)
	if templateID == "" && styleID == "" && briefText == "" {
		return artType, nil, nil
	}
	resolvedType = strings.TrimSpace(artType)
	var tmpl TemplateMeta
	fromTemplate := false
	if templateID != "" {
		t, found := findTemplate(templateID)
		if !found {
			return "", nil, fmt.Errorf("%w: unknown template %q (see `canvi templates`)", errInvalid, templateID)
		}
		if resolvedType != "" && resolvedType != t.Type {
			return "", nil, fmt.Errorf("%w: template %s requires type %s, not %s", errInvalid, t.ID, t.Type, resolvedType)
		}
		tmpl, fromTemplate = t, true
		if resolvedType == "" {
			resolvedType = t.Type
		}
	}
	// A style or a brief with no type says the thing being made is a canvas:
	// both are files a design canvas or a deck carries, and nothing else does.
	if resolvedType == "" {
		resolvedType = "design"
	}
	// The style to paint with: the one asked for, else the template's own, else
	// none at all. A style is a canvas' palette, so it is only offered there.
	style := styleID
	if style == "" && fromTemplate {
		style = strings.TrimSpace(tmpl.DefaultStyle)
	}
	if style != "" {
		if resolvedType != "design" && resolvedType != "slides" {
			return "", nil, fmt.Errorf("%w: a style is for a design canvas or a deck, and this is a %s", errInvalid, resolvedType)
		}
		if _, found := findStyle(style); !found {
			return "", nil, fmt.Errorf("%w: unknown style %q (see `canvi styles`)", errInvalid, style)
		}
	}
	files = map[string][]byte{}
	// The title a person typed is the canvas' title, without touching the rest
	// of canvas.json: the boards, the order and the notes are the layout.
	want := strings.TrimSpace(title)
	if fromTemplate {
		tree, err := readTree(path.Join("templates", tmpl.ID, "project"))
		if err != nil {
			return "", nil, err
		}
		for name, b := range tree {
			files["project/"+name] = b
		}
		if raw, has := files["project/canvas.json"]; !has {
			files["project/canvas.json"] = minimalCanvas(want)
		} else if want != "" {
			if renamed, ok := setCanvasTitle(raw, want); ok {
				files["project/canvas.json"] = renamed
			}
		}
	} else {
		// Nothing to copy: still a canvas, with its name on it and no artboards.
		files["project/canvas.json"] = minimalCanvas(want)
	}
	if style != "" {
		for _, name := range []string{"tokens.css", "DESIGN.md"} {
			b, err := assets.ReadFile(path.Join("design-systems", style, name))
			if err != nil {
				return "", nil, fmt.Errorf("%w: design system %s has no %s", errInvalid, style, name)
			}
			files["project/"+name] = b
		}
	}
	if briefText != "" {
		files["project/BRIEF.md"] = []byte(strings.TrimRight(briefText, "\n") + "\n")
	}
	return resolvedType, files, nil
}

// minimalCanvas is an empty canvas.json: a canvas a person can start drawing in,
// with no artboards yet.
func minimalCanvas(title string) []byte {
	if title == "" {
		title = "Untitled"
	}
	b, _ := json.MarshalIndent(map[string]any{
		"title":  title,
		"boards": map[string]any{},
		"order":  []string{},
		"notes":  map[string]any{},
	}, "", "  ")
	return append(b, '\n')
}

// setCanvasTitle renames a canvas.json, keeping every other field as it was.
func setCanvasTitle(raw []byte, title string) ([]byte, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil, false
	}
	name, err := json.Marshal(title)
	if err != nil {
		return nil, false
	}
	fields["title"] = name
	out, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return nil, false
	}
	return append(out, '\n'), true
}

// formatBrief is a brief written as an object, laid out as the Markdown a person
// reads next to the canvas. Empty parts are left out.
func formatBrief(goal, audience, notes string) string {
	sections := []struct{ head, body string }{
		{"Goal", strings.TrimSpace(goal)},
		{"Audience", strings.TrimSpace(audience)},
		{"Notes", strings.TrimSpace(notes)},
	}
	out, written := "# Brief\n", false
	for _, s := range sections {
		if s.body == "" {
			continue
		}
		out += "\n## " + s.head + "\n" + s.body + "\n"
		written = true
	}
	if !written {
		return ""
	}
	return out
}

// parseBrief reads the brief of a create request: plain text, or {goal,
// audience, notes} for an agent that has the answers and not the words yet.
func parseBrief(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text), nil
	}
	var obj struct{ Goal, Audience, Notes string }
	if json.Unmarshal(raw, &obj) == nil {
		return formatBrief(obj.Goal, obj.Audience, obj.Notes), nil
	}
	return "", fmt.Errorf("%w: brief is a string or {goal, audience, notes}", errInvalid)
}

// catalog answers GET /api/catalog: what a canvas can start from.
func (sv *Server) catalog(w http.ResponseWriter, r *http.Request, c *ctx) {
	ok(w, loadCatalog())
}
