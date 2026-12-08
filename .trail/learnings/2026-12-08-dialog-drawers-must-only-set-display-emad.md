---
title: Dialog drawers must only set display when open
author: Emad
date: 2026-12-08
branch: dev
id: l-0ca8c164
scope: repo
status: active
src: agent
touches:
  - src/public/global.css
  - src/public/styles.css
---

## Decided
- Keep the shared detail drawer as `display: flex` only under `[open]` so the browser's closed-dialog rule can hide it.
- Pin that drawer with physical `left: 0; right: auto`; in this RTL admin UI the drawer belongs on the left.
- Give the user drawer an explicit `inset-inline-start: auto` so the dialog's default opposite inset cannot pull it to the right in RTL.

## Tried and ruled out
- Leaving `display: flex` on the base `.avan-drawer` rule: author styles beat the UA `dialog:not([open])` rule, so a closed drawer stayed visible.
- Mixing physical `left/right` with logical `inset-inline-*: auto`: in RTL the logical autos override the physical pin, leaving the dialog free to resolve to the right side.

## Watch out
- `<dialog>` has UA inset defaults. When using logical drawer offsets, explicitly auto the opposite side; otherwise the fixed width over-constrains and RTL chooses the right edge.

In the code: `src/public/global.css` `.avan-drawer` / `.avan-drawer[open]` and `.user-drawer`; `src/public/styles.css` is rebuilt with `npm run build` from `src/`. Verified with headless Chromium: closed drawer `display=none`, open drawers `left=0` in `dir="rtl"`.
