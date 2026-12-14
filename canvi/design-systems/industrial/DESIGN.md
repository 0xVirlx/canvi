# Industrial Utility

Made by people who maintain things: concrete, safety yellow, stencilled labels,
numbers in a monospaced grid. Surfaces look machined rather than polished. Edges
are square, borders are drawn, and every element lines up with something else.

## Type
- Display: Archivo or Helvetica, 700, uppercase, letter-spacing 0.02em for
  headings over 40 px, tighter at smaller sizes.
- Body and all data: monospace (JetBrains Mono, then system mono) at 13–15 px.
- Labels: 11 px uppercase, 0.16em tracking, with a 2 px amber tick before them
  when they head a block.
- Numbers are always `tabular-nums` and right-aligned in tables.

## Spacing
- 4 px base grid: 4 / 12 / 20 / 36 / 60. Everything is a multiple of four.
- Blocks butt together with 1 px borders instead of gaps. Interior padding 20 px.
- Page margin 40–56 px; header band 64 px tall.

## Hierarchy
- A full-width header band carries the title; sections are boxed and labelled.
- Emphasis is a fill, not a tint: amber block behind black text, or a bold
  uppercase line. No italic anywhere.
- Dense by design. If a screen has room, add information, not padding.

## Surfaces and borders
- Every panel is `--surface` with a `1px solid var(--border)` outline and
  `--radius: 0`. No shadows, no transparency.
- Divider rules inside panels use `--border`; the outer border is heavier.
- Amber is for warnings, active tabs and one primary action per screen.

## Avoid
- Rounded corners, soft shadows, pastel tints, gradients of any kind.
- Sentence-case titles, serif faces, centred layouts.
- Decorative icons: use a monospace character or a drawn square instead.
