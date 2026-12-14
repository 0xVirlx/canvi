# SaaS Dark

An instrument panel for people who are in it all day: dark, calm, dense where
the data is and generous where the reading is. Light comes from the surface
ladder, not from glow. The accent is a signal, used the way a status LED is.

## Type
- Inter throughout. 600 for titles, 500 for labels and buttons, 400 for body.
- Page title 24–28 px; section label 12 px uppercase 0.08em tracking, muted.
- KPI numbers 32–40 px, 600, `tabular-nums`; their delta 13 px beside them.
- Table cells 13–14 px, row height 52 px, right-align numbers.
- Body text 14–16 px, line-height 1.5. Never smaller than 12 px anywhere.

## Spacing
- 24 px padding inside cards, 20 px gap between them, 32 px page padding.
- Sidebar 232–248 px wide with 12 px inner rhythm.
- Grid: 4 KPI across, then a 2:1 split of chart and table on wide screens.

## Hierarchy
- One page title per view; the date range sits beside it, not above it.
- Cards are equal in weight; a single card may be promoted with the accent, and
  only when it answers the question the page is about.
- Status is a pill: tinted background at 14% accent, accent text, 11 px caps.
- Charts: bars or lines in `--accent`, axes in `--border`, labels muted.

## Surfaces and borders
- Ladder: `--bg` page, `--surface` card, `--border` 1px outline. Shadows only on
  overlays, never on cards.
- `--radius` 12px for cards, 8px for pills and inputs, 6px for bars.
- Text on accent is `--on-accent`; text on surface is `--fg` or `--muted`.

## Avoid
- Purple gradients, neon glows, glassmorphism, blurred blobs.
- Five KPI cards, rainbow series colours, 3D charts.
- Pure black backgrounds and pure white text: both vibrate for hours.
