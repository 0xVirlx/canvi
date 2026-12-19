# Canvi

The canvas' own look, the one the shell and every built-in editor are drawn in:
a warm near-black ground, bone ink, one grotesk, and no colour accent at all.
Emphasis comes from size, weight and air; the one filled element on a screen is
bone on ink. It should read like an instrument, not a landing page.

## Type

One family only: Hanken Grotesk (400–700), then `system-ui`.

| Token | Value | Weight | Set as |
|---|---|---|---|
| Display | 32–48 px | 600 | line-height 1.12, tracking -0.02em |
| Title | 20–24 px | 600 | line-height 1.2, tracking -0.01em |
| Body | 14–16 px | 400 | line-height 1.5, measure 60–72 characters |
| Label | 11–12 px | 600 | uppercase, tracking 0.08em, muted |
| Figure | 24–32 px | 600 | `tabular-nums`, its label beside or under it |

- Scale is 12 / 14 / 16 / 18 / 20 / 24 / 28 / 32 / 36 / 40 / 48. 16 is body.
  Nothing below 12 px, and no size between two steps.
- Two weights on a page, three at most: 400 for reading, 600 for titles and the
  one action, 500 for buttons and menu rows. No light, no black.
- Never bold to shout. If a line must stand out, it gets size or space first,
  and weight second.

## Palette

Every colour in a page is one of these ten, through its token; a literal hex is
only the fallback inside `var(--x, #hex)`. Nothing else, no second accent.

| Token | Hex | Use |
|---|---|---|
| `--bg` | `#161616` | page ground |
| `--surface` | `#1c1c1c` | panels, inputs, hover fill |
| `--fg` | `#eceae6` | body and title ink |
| `--muted` | `#aaa7a1` | labels, secondary text, placeholders |
| `--border` | `#353432` | hairlines, outlines, dividers |
| `--accent` | `#f2efe9` | the one filled action, active state |
| `--on-accent` | `#12120f` | ink on the accent fill |

- Contrast floor: body and muted text 4.5:1 on their surface; display 3:1.
  `--muted` on `--surface` is the usual failure: check it, do not assume it.
- The accent is bone, not a hue. A screen has one accent fill and one only;
  everything else is a hairline outline on `--bg`.
- State is never colour alone: an active row also gains weight or a mark.

## Spacing and shape

- 4 px base: 4 / 8 / 12 / 16 / 24 / 32 / 48. Related items 8 px apart, groups
  24 px, sections 32–48 px.
- `--radius: 8px` for buttons, inputs, panels and images; pills at 999px only
  for tags and avatars. No 20 px cards, no square-cornered mockups.
- Hairlines are `1px solid var(--border)`; the outline of a control is an inset
  box-shadow, never a drop shadow. A shadow belongs to overlays (dialogs,
  popovers, the comments rail) alone.
- Bars and rails are separated by a hairline, not by a shadow or a tinted band.

## Hierarchy

- One title per view, the thing the page is about, in the largest type. The
  line under it qualifies it and never repeats it.
- Density matches the artifact: a dashboard is dense, a landing page is not, a
  slide is one idea. Padding is not a substitute for content.
- An element earns its place: a card that repeats its own label is noise, a
  chart without a baseline is decoration.

## Avoid

- Purple-blue gradients, glass, glow, blurred blobs, neon.
- Colour accents, badge confetti, emoji as icons, stock illustrations standing
  in for hierarchy.
- Pure `#000` ground or pure `#fff` text; shadowed white cards on grey.
- A second typeface; more than three weights; centred body copy.
