---
name: canvi-design
description: Designing on a Canvi design canvas with professional judgement. Use when asked to design, redesign or improve screens, a landing page, dashboard, mobile app, deck, report or portfolio; when a brief is open and needs visual directions before pixels; or when a canvas needs a style, tokens or a design pass. Covers templates, the one design system `canvi`, `canvi brief`, `canvi lint`, and the review that keeps work from looking machine-made. To publish or edit something that is not a design canvas, use the `canvi` skill.
---

# Designing in Canvi

A design canvas is artboards on a pan-and-zoom surface that a person selects,
retypes, restyles and moves. Your contribution is the decisions: what the screen
says, what it emphasises, and what it refuses to do. The person can undo any of
it by clicking, so leave them a structure worth keeping.

## Start from a canvas, not from a blank file

```
canvi styles                                    # the one system, canvi: id, name, summary, palette
canvi templates                                 # the six starting points: id, type, style
canvi new design --title "Onboarding" --template mobile-app --style canvi
```

That prints the id and creates `project/canvas.json`, the artboards, and three
files that are the real design brief:

- `project/BRIEF.md` — who it is for, what it must achieve, what is out of scope.
- `project/DESIGN.md` — how the chosen style is meant to be used, and what it avoids.
- `project/tokens.css` — the ten custom properties every artboard reads.

Read all three before writing anything. Start every artboard with
`:host { background: var(--bg); color: var(--fg); font-family: var(--font-body) }`
and continue with `var(--surface)`, `var(--muted)`, `var(--accent)`,
`var(--on-accent)`, `var(--border)` and `var(--radius)`, each with a literal
fallback: `color: var(--muted, #666666)`. The fallback is what the artboard shows
if it is ever published without its tokens file.

When a canvas already exists, `canvi get ID --dir work` first and read
`work/project/` as it is. People edit by hand; tokens may have moved since you
last saw them. If a person made the canvas themselves from **New**, there is no
brief: `canvi brief ID` prints whatever exists, and the answer may be empty.

## Read the brief before the first pixel

`canvi brief ID`. If it is thin, ask three questions and nothing more: who reads
this, what is the one action they should take, and what must not change. Write
the answers into `project/BRIEF.md` so the next pass does not re-litigate them,
and publish it with the work.

A brief that says "make it look good" is not a brief. So is a brief with five
audiences. Say so once, propose the narrow version you can design for, and move.

## An open brief gets three directions, side by side

When the style is undecided — a new canvas, "something modern", "you choose" —
do not pick silently and do not deliver one screen. Deliver three directions on
the same canvas, so the person compares instead of imagining:

- Same three screens, same copy, same sizes, three visual languages. There is
  one style in the catalogue, `canvi`: the three directions are three deliberate
  modifications of it (denser, quieter, louder), not three other styles.
- One row per direction, 80 px between artboards, and a `title1` note above each
  row naming it by intent: "A — dense and technical", "B — quiet and editorial",
  "C — loud, one accent". Add one sticky per direction saying what it costs:
  "needs photography", "works on 6 lines of copy, not 12".
- A canvas has one `project/tokens.css`, so three directions cannot all read
  `var(--accent)`. For the round of comparison, give each direction's artboards
  explicit values (a literal hex, a literal font stack). When one is chosen,
  write those values into `tokens.css` and put the artboards back on `var()`.
- Three, not five. Never mix two directions inside one artboard, and never let
  the three differ in content: the comparison has to be about design.

After the choice: say which direction won and why in one sentence, then drop or
park the others in a row marked "not chosen". Do not delete work the person may
want to return to without asking.

## Align, then expand

One round of conversation, then the whole set:

- Expand in the order a person moves through it, one artboard per screen, and
  wire the links (`<a href="Detail.html">`) so **Play** is a real prototype.
- Sizes and frames: phone 390×844 with `"frame": "iphone"`; desktop 1280×800 or
  1280×860 with `"frame": "browser"`; a slide 1280×720; a printed page 900×1160
  with no frame. Match the frame to the artifact, not to taste.
- Copy is written, not filled: real names, real numbers with units, real verbs.
  If you do not know the number, write the shape of the sentence and flag it.
- States exist: a table has a past-due row, an empty state has a next action, a
  form has an error line. A screen with only the happy path is half a screen.

## Before you publish

```
canvi lint work                 # frames, sizes, palette, contrast, slide type, links
canvi publish work --id ID --msg "Hero, pricing, three directions dropped"
```

Run `canvi lint` on the folder (or on the artifact id) and fix what it reports
before publishing: a missing `frame`, a slide under 24 px, a link to a file that
does not exist, a colour outside the tokens, two artboards overlapping. It is
cheaper than a person finding it in Play.

Reading a canvas back never needs a browser. In T3 Code, if the person asked to
see it — "open it", "show me", "preview" — check `preview_status` first and
`preview_open` the URL you just published. Do not open a browser to check your
own work unless they asked for the window.

## Keep the vocabulary

The ten tokens are the contract between the design, the person and the style:

`--bg --fg --surface --muted --accent --on-accent --border --radius --font-body --font-display`

- Do not invent `--primary`, a second accent or a seventh colour. If the screen
  needs one, the style is wrong — that is a conversation, not a new variable.
- Styles the person should be able to change go **inline** on the element, where
  the panel can edit them. The `<style>` block keeps `:host` and link colours.
- Change the style by changing `tokens.css` first, one file, then republish and
  look at every artboard. If one still looks wrong afterwards, it hardcodes
  something that belongs in a token.

## Publishing: `--replace` loses the design

A design canvas is a folder: artboards, `tokens.css`, `DESIGN.md`, `BRIEF.md`,
and anything under `img/`. `canvi publish` keeps every file you do not send.
`--replace` drops every file you do not send — including those three — and the
canvas loses its palette, its rules and its brief; every artboard silently falls
back to the literal values baked into it.

So publish without `--replace`. If it is genuinely needed, send the three files
in the same publish, and confirm with `canvi get ID --dir work` afterwards that
they are still there.

## Anti-AI-slop checklist

Read this against your own work, not someone else's.

- **Hierarchy is real.** Squint: one element is biggest and it is the thing that
  matters. If the title, the button and the metric shout equally, there is none.
- **Two typefaces.** One display, one body. Sizes from a scale (32 / 40 / 56 /
  72), not ad hoc numbers. Body text 14–18 px, slides 24 px and up.
- **Contrast is measured.** `--muted` on `--surface` is the usual failure; check
  it, not just `--fg` on `--bg`. Body text needs 4.5:1.
- **No stock moves.** Purple-blue gradient hero, glassmorphism, drop-shadowed
  white cards on grey, emoji as icons, three identical feature cards that say
  the same thing in different words, a 20 px radius on everything.
- **Copy is human.** No "Lorem ipsum", no "Unlock the power of", "seamless",
  "supercharge", "revolutionise". Name the product, the number, the verb.
- **Every element earns its place.** A card that repeats its own label is noise.
  A chart without a baseline is decoration.
- **Density matches the artifact.** A dashboard is dense; a landing page is not;
  a slide is one idea. Padding is not a substitute for content.
- **Spacing is systematic.** 4 / 8 / 12 / 16 / 24 / 32 / 48. Equal gaps in a row,
  shared left edges, nothing at 13 px from nowhere.
- **Labels are readable.** "Revenue, October" not `MTRC_OCT_V2`. Uppercase
  eyebrows carry letter-spacing; body copy does not.
- **Nothing under 12 px**, and no grey so light it disappears on a projector.

## After a style change, or a hard review

Read the canvas as a person would: `canvi get ID --dir work`, then look at the
artboards in order. Ask what the eye does first, second and third, and whether
that is the intended order. Fix the smallest number of things that changes the
answer — usually one size, one colour, one gap. Publish with a message that says
what you changed, so the version list reads as a design history rather than a
list of saves.
