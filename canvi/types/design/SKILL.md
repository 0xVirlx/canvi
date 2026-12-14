# Design canvas

A design canvas is artboards laid out on a pan-and-zoom surface. A person edits
them in the browser: click to select, double-click to retype text, change
styles in the panel, drag artboards, add notes. You change the same files with
`canvi`. You write only under `project/`.

## Files

`project/canvas.json`, the index:

```json
{"title": "Onboarding",
 "boards": {"Main.html": {"x": 0, "y": 0, "w": 390, "h": 844, "title": "Welcome"},
            "Plans.html": {"x": 470, "y": 0, "w": 390, "h": 844, "title": "Plan picker"}},
 "order": ["Main.html", "Plans.html"],
 "notes": {"n1": {"x": 0, "y": -240, "text": "Onboarding", "kind": "title1"},
           "n2": {"x": -300, "y": 0, "w": 220, "text": "Needs an annual toggle", "fill": "yellow"}}}
```

- `boards`: one entry per artboard file, keyed by file name. `x`, `y`, `w`, `h`
  are canvas pixels. Leave 80 px between artboards in a row and 120 between rows.
  An optional `"frame"` shows the artboard inside a device: `"iphone"` for a
  phone screen, `"browser"` for a web page, and `"none"` or no key at all for a
  printed page or anything that should be shown as it is.
- `order`: the same names, back to front.
- `notes`: a sticky (`w`, `fill`: yellow, gray, blue, green or pink; `s`
  scales it, so 4 is four times the size, for a canvas of large artboards) or, with
  `"kind": "title1"`, a large title for a row of artboards. Put a title about
  240 px above its row.
- Keep every key you are not changing. People move and add things.

`project/<Name>.html`, one per artboard: an HTML fragment, not a full page.

```html
<style>
:host { background: #ffffff; color: #14161a; font-family: Inter, system-ui, sans-serif }
a { color: #1240e0 }
</style>
<div style="height: 100%; box-sizing: border-box; padding: 40px; display: flex; flex-direction: column; gap: 16px">
<h1 style="margin: 0; font-size: 40px; line-height: 1.05">Arc reading lamp</h1>
<p style="margin: 0; font-size: 16px">A warm 2700 K lamp for late chapters.</p>
<img src="img/lamp.png" alt="The lamp on a desk" style="width: 240px; border-radius: 8px">
<a href="Plans.html" style="font-weight: 600">See the plans</a>
</div>
```

Rules that matter:

- Styles a person should be able to change go **inline** on the element. The
  panel edits inline `style`. Use the `<style>` block only for basics:
  `:host` (the artboard's own background, colour, font) and link colours.
- Each artboard's styles are scoped to that artboard.
- Write copy as literal text so it can be retyped in place.
- No scripts: they do not run. Artboards are static.
- An `<a href="Other.html">` to another artboard file is followed in Play, so
  a set of artboards with links is a clickable prototype.
- Images: put the file under `project/img/` and reference it as `img/name.png`.
- Fonts: a Google Fonts `<link rel="stylesheet">` at the top of the fragment.
- File names: letters, digits, `-`, `_`, ending `.html`, directly in `project/`.
- Sizes: phone 390×844, desktop 1280×800.

## Palette, rules and the brief

Three files under `project/` belong to the canvas, not to one artboard. Write
them once, keep them, and publish them with the artboards:

- `project/tokens.css` — ten custom properties on `:host`: `--bg --fg --surface
  --muted --accent --on-accent --border --radius --font-body --font-display`.
  Artboards read them, always with a literal fallback (`var(--muted, #666666)`)
  so an artboard still looks right on its own.
- `project/DESIGN.md` — how the style is used: type, spacing, hierarchy,
  surfaces, and what to avoid. Short, 25 to 45 lines, in sentences.
- `project/BRIEF.md` — who the canvas is for, what it must achieve, what is out
  of scope. `canvi brief ID` prints it.

```
canvi new design --title "Onboarding" --template mobile-app --style organic
canvi templates                # the starting artboards and their links
canvi styles                   # the palettes: swiss, editorial, saas-dark, industrial, organic, brutalist
canvi lint .                   # frames, sizes, palette, contrast, links
```

`--template` copies a starting set of artboards and its `canvas.json`; `--style`
writes `tokens.css` and `DESIGN.md`. Without either, the canvas is empty and the
artboards use their own colours.

All three files live under `project/`, so `publish --replace` deletes any of them
you do not send, and every artboard falls back to its literal values. Publish
without `--replace`, or send them in the same publish.

## Making and changing a canvas

```
canvi new design --title "Onboarding"          # prints the id
mkdir -p work/project && cd work               # write canvas.json and the artboards under project/
canvi publish . --id ID --msg "First two screens"
```

To revise: `canvi get ID --dir work` first (people may have edited by hand),
change files, then `canvi publish work --id ID`. Files you do not send are
kept. To remove an artboard, pass `--rm project/Name.html` and publish a
`canvas.json` without it. If the publish is refused because the canvas changed,
pull again, redo your change on the new files, and publish again.

"This one" in a request means what the person has selected:
`canvi doc get ID users/<their login>/view` gives the artboard and the text.

Artboards from a claude.ai Design canvas (`.dc.html` files with an `<x-dc>`
template) also display and edit here, as long as they are static. To bring
one over: copy its `project/` files as they are, save each image it uses
(`/_blob/<id>`) as `project/img/<id>.png`, and replace `/_blob/<id>` with
`img/<id>.png` in the artboards.
