# Neo Brutalist

Structure left showing. Thick black outlines, flat electric fills, type that is
too big on purpose, and information arranged in blocks that could be cut out with
scissors. It is loud but honest: no gradients pretending to be depth, no soft
shadows pretending to be paper.

## Type
- Display: Arial Black / Helvetica Black, uppercase, 72–120 px, line-height
  0.92, letter-spacing -0.02em. Tight enough that lines nearly touch.
- Body: Space Mono or system mono at 14–16 px, line-height 1.5.
- Labels: 11–12 px uppercase mono, 0.12em tracking, in a filled box.
- Mixing sizes is the point: one huge line, then small dense text beside it.

## Spacing
- Hard 8 px grid with 24 / 32 / 48 between blocks. Blocks can touch, separated
  by a 2–3 px rule instead of air.
- Page padding 40–56 px. Blocks span the full column: no floating cards.
- Align every block to the left edge of another block.

## Hierarchy
- A block either carries a statement or carries data. Never both.
- Accent is a fill with `--on-accent` text, used on one block per screen and on
  every link underline.
- Numbers are set huge in display weight; their labels sit in small caps below.

## Surfaces and borders
- `--surface` white blocks on `--bg` grey, outlined `2px solid var(--border)`,
  `--radius: 0`. Offset "hard shadow" (a solid offset block) is allowed once.
- Tables have real grid lines in `--border`; header rows use `--accent`.
- No transparency, no blur, no border-radius anywhere.

## Avoid
- Soft shadows, pastel gradients, rounded pills, glossy gradients on buttons.
- More than two type sizes per block, and centred everything.
- Loud styling on top of vague copy: the words still have to be specific.
