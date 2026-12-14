# Swiss Minimal

Type on a visible grid, one accent, no decoration that is not information. The
page should look as if it was set rather than designed: everything flush left,
everything aligned to a column, whitespace doing the separating.

## Type
- Display and body are the same family: Inter, then Helvetica. Weight 600 for
  headings, 400 for text. No light weights, no second face.
- Display sizes are large and tightly set: 56–72 px, line-height 1.02,
  letter-spacing -0.03em.
- Body 16–18 px, line-height 1.55, measure 60–72 characters.
- Eyebrows and labels: 11–12 px, uppercase, 0.14em tracking, muted.
- Numbers in tables and KPIs use `font-variant-numeric: tabular-nums`.

## Spacing
- 12 columns, 24 px gutter, 64 px page margin on desktop.
- Spacing scale is 8 / 16 / 24 / 40 / 64. Anything between those is a mistake.
- Related items sit 8 px apart; groups 40 px; sections 64 px.

## Hierarchy
- One idea per screen, stated in the largest type. The subtitle qualifies it and
  never repeats it.
- Emphasis comes from size and position, not from colour. Accent colour is
  reserved for the single main action and for a rule that marks a state.
- Hairlines (`1px solid var(--border)`) separate sections; they are the only
  ornament allowed.

## Surfaces and borders
- Flat fills only: `--bg` for the page, `--surface` for a panel. No shadows.
- `--radius` stays at 4px. Buttons, inputs and cards share it.
- Accent fills carry `--on-accent` text and nothing else.

## Avoid
- Centred paragraphs, gradients, drop shadows, glass, rounded 20px cards.
- More than one accent colour per screen, badge confetti, emoji as icons.
- Decorative illustrations or icons standing in for hierarchy.
