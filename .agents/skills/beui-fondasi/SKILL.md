---
name: beui-fondasi
description: Build or edit any UI in this fondasi (Go + templ + HTMX + Alpine + Tailwind v4) starter with its beUI design system (token layer in web/assets/input.css, primitives in web/templates/components.templ + layout.templ). Use for pages, auth forms, layouts, cards, tables, menus, badges, toasts, theme toggle, and porting new be-ui (beui.dev) components to server-rendered HTML, so generated apps keep one consistent beUI visual language instead of inventing a parallel style. This template stays HTML — never introduce React/Vue/Svelte or a client component runtime.
---

# beUI for fondasi (templ)

This starter renders server-side HTML (Go `templ` + HTMX partials + Alpine
sprinkles + Tailwind v4). beUI is adopted as a **token layer + class maps**,
not as components: there is no React, no `motion/react`, no client build
beyond the existing esbuild asset bundle. Every UI must look right as plain
server-rendered HTML with JS disabled; Alpine/HTMX are progressive
enhancement only (see AGENTS.md "HTMX vs Alpine" and "UI definition of
done" — those rules win over anything here).

## 1. Token layer — the only palette

Source of truth: `web/assets/input.css` (adapted verbatim-value copy of
be-ui's `lib/theme-css.ts` `THEME_CSS` consumer subset). Semantic tokens
switch under `.dark` on `<html>` (set sync pre-paint by `web/assets/theme.js`):

`--background`, `--foreground`, `--card`, `--card-foreground`, `--popover`,
`--primary`, `--primary-foreground`, `--secondary`, `--muted`,
`--muted-foreground`, `--accent`, `--destructive` (= `--danger`), `--success`,
`--warning`, `--border`, `--border-strong`, `--input`, `--ring`, plus ease
tokens `--ease-out`, `--ease-in-out`, `--ease-drawer` (Tailwind `ease-out`
etc. utilities).

Rules:

- Use semantic utilities only: `bg-background`, `bg-card`, `bg-popover`,
  `bg-primary`, `bg-muted`, `text-foreground`, `text-muted-foreground`,
  `text-primary-foreground`, `text-destructive`, `text-success`,
  `border-border`, `border-input`, `ring-ring`, `outline-foreground`.
- **Never** `gray-*`/`red-*`/`green-*` palette classes for themed surfaces,
  and **never** `dark:` variants for them — tokens already flip under
  `.dark`. Sole exception: `dark:hidden`/`dark:block` on the theme-toggle
  sun/moon icons in `layout.templ`.
- Hardcoded hex is banned in templates (Google-button brand SVG fills are
  the one exception — they are a logo, not theme).
- Overlays that must stay dark in both modes (modal backdrop) use
  `bg-black/50`, directly, both modes.

## 2. Primitive inventory (reuse before inventing)

All in `web/templates/components.templ` unless noted; class maps are the
beUI ones (pill shapes, `rounded-2xl` cards, token colors):

- `Field` / `FieldVal` — label + pill single-line input
  (`min-h-[44px] rounded-full border-border bg-background`, focus
  `border-foreground/40 ring-2 ring-ring/40`); error variant `border-destructive`
  + `ring-destructive/25` + icon message (`role="alert"`, `aria-invalid`,
  `aria-describedby`). Text inputs are `text-base` (16px) so iOS Safari
  doesn't zoom — keep it.
- `Button` — primary pill submit (`rounded-full bg-primary
  text-primary-foreground`, hover `bg-primary/90`, press
  `active:scale-[0.97]` with `transition duration-150 ease-out`; the CSS
  scale stands in for beUI's spring press). Inline primary/secondary
  buttons on pages follow the same maps: primary = pill `bg-primary`;
  secondary = pill `border-border bg-background hover:bg-muted`.
- `TopError` — destructive alert (`border-destructive/30 bg-destructive/10
  text-destructive rounded-2xl`), `role="alert"`. `ErrorFragment` — the
  swappable HTMX error line, same tone.
- Cards — `rounded-2xl border border-border bg-card text-card-foreground`
  (auth panels, list rows, stat cards). Popovers/menus/dialogs use
  `bg-popover text-popover-foreground` + `ring-1 ring-border` + soft shadow
  `shadow-[0_8px_24px_-8px_rgb(0_0_0/0.16)]`.
- `EmptyState` — dashed `border-border bg-card/60`, muted text.
- `Pagination` — pill outline links (`bg-background`, hover `bg-muted`),
  tabular-nums current-page chip on `bg-card`.
- `Avatar` — initials chip is just
  `rounded-full bg-primary text-primary-foreground` (nav trigger, home card).
- `ToastStack` (`layout.templ`, state in `web/assets/app.js`
  `Alpine.data("fondasiShell")`) — server flash seeds a toast via
  `flashToastCall` (success → "Done", error → "Something went wrong",
  info → message as title), and the header bell pushes the demo info
  toast ("No new notifications" — same as dulak-beui; there is no
  notifications backend). Stack behaviour mirrors be-ui's
  `useAnimatedToastStack`: 4200ms default, limit 5, pause-on-hover/focus
  holds the countdown, `.beui-toast-in` entrance. Rows: `bg-card` +
  `ring-1 ring-border`, status chip `bg-foreground/[0.06]` with
  success/destructive/primary SVG icon, title+description, 44px dismiss.
  Deviations: independent stacked cards (no morphing island pill/swipe),
  instant unmount, flash is one seed toast per page load.
- `PageHeader` — shared page title block (2xl/3xl bold title + muted
  description left, optional actions right via children). Use on content
  pages (todos/notes/profile) instead of hand-rolling headers.
- `QuickCard` — whole-card link (icon chip via children, title + sliding
  arrow, muted description, `hover:border-strong`). Home patterns:
  guest = wide container (`max-w-6xl`) + Orbit-style hero (announcement
  pill, 7xl headline with inline brand mark, subcopy, big pill CTAs, plain
  background — no glow) + static app-window mock + QuickCard feature grid;
  authed = Dulak
  dashboard pattern (PageHeader greeting, stat row from real counts in
  the Home handler, QuickCard links). List pages (todos/notes): PageHeader
  (+ primary action), composer/search card, rows with icon chips and
  `hover:border-strong`; done todos get the success-tinted toggle.
- Profile page (`web/templates/profile.templ`, handlers
  `internal/handler/profile.go`): account summary card (initials avatar,
  verified + role badges), display-name form (blank falls back to email),
  password form (current-password verified, skipped for Google-only
  accounts; other sessions revoked, current stays). Email is read-only
  (changing it needs a re-verification flow). Avatar is the initials chip —
  no uploads (fondasi has no upload storage; that's a separate design
  decision, not a gap to improvise).
- Composer bars (todo create, notes search) — `bg-card` shell with
  `focus-within:border-foreground/40 focus-within:ring-2 focus-within:ring-ring/40`.
- Theme toggle (`layout.templ` + `theme.js` + `app.js`) — circle button,
  circular View Transition reveal from the click point
  (`startViewTransition` + `--beui-vt-x/y/r` + `beui-theme-reveal` keyframes
  in `input.css`, 700ms easeOutQuint; sun/moon icons crossfade + rotate via
  pure CSS stacking, no template change), instant fallback for reduced
  motion / no VT / keyboard.
- `Brand` / `BrandMark` (`layout.templ`) — the app logo lockup, following
  Dulak's `Brand` proportions (28px mark, `gap-2`, 15px bold wordmark):
  a stroke-drawn F-on-a-slab glyph on a rounded tile. The tile stays fixed
  dark (#171717) with a light glyph in BOTH modes (never invert to a white
  tile in dark mode — it reads flat), edged by a hairline `border-strong`
  ring; the slab uses `--accent`. `web/assets/favicon.svg` is the same
  geometry at 64px — keep the two in sync. Used in the guest bare row, the
  mobile header/drawer, and the sidebar (there the wordmark carries
  `beui-sidebar-label` and hides in the rail; the mark always shows).
  Never set the wordmark alone without the mark.
- **Shell** (`layout.templ`: `Sidebar`, `SidebarNav`, `MobileDrawer`,
  `AuthedHeader`, `ThemeToggleButton`) — Dulak-style shell for logged-in
  pages. Guests get a transparent marketing header (32px brand, centered
  nav, theme + log in + get started; wide `max-w-6xl` container on home)
  and a **separate auth shell** on auth pages (no header at all — centered
  card, corner theme toggle only). Never share one shell across guest
  home/errors and auth. Desktop: fixed
  sidebar expanded 264px / rail 76px (`.beui-sidebar-*` CSS in `input.css`
  keyed off `html.beui-sidebar-collapsed`, set pre-paint by `theme.js` from
  `localStorage fondasi-sidebar`, toggled by `app.js`
  `#sidebar-collapse-toggle`), labels hide + icons center when collapsed
  (`aria-label`/`title` keep the name). Header: collapse toggle + active
  section label + notifications bell + theme toggle. Footer: user dropdown opening upward
  (name/email header, profile/admin rows, destructive log out — rows follow
  beUI `MENU_ITEM_CLASS` metrics verbatim: `px-3 py-1.5` rows, `size-4`
  stroke-2 icons, `p-2` panel, `-mx-2 my-1` separators; don't improvise
  menu padding/heights). Mobile: drawer sheet (264px,
  `ease-drawer` slide, backdrop, Esc/backdrop close, body scroll-lock,
  focus moves to the close button) — never the rail. Content stays
  `max-w-3xl` centered in the remaining column. Deviations from Dulak by
  decision: no ⌘K command palette (three destinations — a palette here is
  demo chrome), active pill is a static tint (no shared-layout glide).
  The bell is a demo toast trigger (no notifications backend), same as
  dulak-beui — don't present it as real. Server-rendered expanded by
  default, so no-JS still navigates.

New page chrome goes through `Layout(title, desc, user, extraHead)` and the
primitives above. Tables sit in a `bg-card` wrapper with `divide-border`
rows; role/status via pill badges (`bg-primary` for admin-level,
`border-border bg-background` otherwise) and `text-success` +
`bg-success` dot for verified states.

## 3. Porting a new be-ui component here

1. Read the upstream source in the be-ui repo (`components/motion/<slug>.tsx`
   — class maps in `button.ts`/`card.ts`-style siblings). Copy the class
   maps verbatim; swap any hardcoded palette (emerald/amber/hex) for the
   §1 tokens.
2. Decide the interaction owner by the AGENTS rule: **server data → HTMX
   partial** (keep `method`+`action` no-JS fallback), **local state →
   Alpine** (`x-data`, `x-show`, `x-cloak` on gated markup, `aria-expanded`
   kept in sync), **pure looks → CSS**.
3. Translate motion: beUI springs/shared-layout → CSS transitions/keyframes
   with the token eases (`duration-150 ease-out`, `.beui-*` plain-CSS
   animations in `input.css` when state is JS-driven); `useReducedMotion`
   → `prefers-reduced-motion` media query. Document every deviation in a
   comment on the templ component (what upstream does, what replaces it).
4. Keep fondasi invariants that differ from upstream: touch targets
   `min-h-[44px]` (beUI `md` is `h-10` — 44px wins here), pill inputs stay
   `text-base`, no emojis (SVG icons only), CSRF field on every POST form.

Known non-portable upstream behaviours (simplify, don't fake): spring
physics/velocity, shared-layout pill glides and morphing
trigger→panel (use static active state / scale+fade enter), morphing
toast island (stacked cards, see ToastStack above), swipe/drag gestures, exit
animations for HTMX-swapped-out content (new content animates *in* via
CSS; old content is replaced instantly).

## 4. Build constraints (templ-specific, learned the hard way)

- After editing any `*.templ`: `make gen` (regenerates committed
  `*_templ.go`; CI fails if stale). CSS: `make css` rebuilds
  `web/static/app.css` from `input.css` (Tailwind CLI, no Node).
- Tailwind scans **only** `web/templates/**/*.templ`. Classes that exist
  only in JS strings or Go string concatenation outside templates will not
  be generated — put JS-state styles in plain CSS classes in `input.css`
  (`.beui-toast-in` is the pattern), never `@apply` tricks.
- CSP: no inline `onclick` / `<script>` blocks. Behaviour JS goes in
  `web/assets/app.js` (esbuild entry); `theme.js` stays a plain copied
  sync pre-paint file, never bundled.
- Alpine timing: `layout.templ` loads `app.js` **sync, before** the Alpine
  CDN script, and `app.js` registers components on `alpine:init`.
  Deferred scripts run after Alpine has already started (registering
  `Alpine.data` there silently fails — components undefined in console).
  Don't reorder the head scripts or re-add `defer` to app.js.
- Asset outputs in `web/static/` are build output — never edit by hand.
- This skill ships through the scaffolder (`scripts/new` clones the repo,
  stripping only `.git`/`.fondasi`/`data`), so keep it accurate.

## 5. Responsive / mobile UX (mandatory, not polish)

Most traffic is mobile. Verify at 360–390px in the browser before desktop
is considered (AGENTS "UI definition of done" already requires this):

- Touch targets ≥44px (`min-h-[44px]` on every button/link/row), ≥8px gaps.
- No hover-only functionality: dropdowns/modals open via tap/click and
  keyboard (Esc), focus-visible styles everywhere.
- Text inputs `text-base` (16px) on touch — no iOS focus zoom. Dialogs
  inset from viewport edges (`p-4`) and fit 360px wide; bottom sheets
  start anchored to the bottom edge.
- Tables/lists never squeeze: wrap wide content in `overflow-x-auto`.
- Authed pages get the drawer sheet on mobile (never the rail); guests get
  the bare brand+theme row (no nav to hide). Keep primary actions reachable
  — never the sole path to a feature tucked behind a hover or a tap target
  under 44px.

## 5b. The vibe (non-negotiable) — copy patterns, never improvise

Fondasi beUI = quiet, hairline, pill-shaped, token-colored, lowercase copy.
Every page must look like it belongs to the same family as home/todos/
notes/profile today — light airy surfaces, subtle borders, one primary
action per block, generous but systematic spacing.

DO:

- Semantic tokens only (§1); hairline `border-border` surfaces; shadows
  **only** on menus, toasts, and dialogs — plain cards stay flat.
- Pill buttons/inputs, `rounded-2xl` cards, `rounded-xl`/full icon chips
  (`bg-foreground/[0.06]`), stroke icons (size-4 in menus, size-5 in nav,
  stroke 1.5–2, round caps).
- PageHeader + composer/search card + card rows for list pages; stat row +
  QuickCards for dashboards; centered hero only for the guest landing.
- Fondasi copy voice: lowercase titles/labels, sentence-case descriptions,
  no emojis (SVG icons only; geometric glyphs like × ✓ → may function as icons).
- `min-h-[44px]` on primary actions/nav rows; 16px (`text-base`) inputs.

DON'T (each of these has shipped as a bug before):

- Invent menu/item metrics, paddings, radii, or shadows. If Dulak or be-ui
  has the equivalent (menu rows, toast rows, dialog, dashboard stat),
  copy its class map verbatim and note any deviation in a comment.
- New palettes, hex colors, or gradients at all (the guest hero is a plain
  background — no glow/wash effects). No `gray-*`/`dark:` shortcuts.
- Centered text on content pages (hero and auth cards only), hover-only
  affordances, placeholder-only labels, fake data (counts must come from
  real queries), demo chrome presented as real (palette, fake notifications).
- One-off component copies when a primitive in §2 exists — extend
  `components.templ` instead of hand-rolling page-local variants.

Before writing UI: find the Dulak/be-ui equivalent (Dulak page/component
path or be-ui `components/motion/<slug>`), copy its metrics, then
screenshot-compare against the nearest existing fondasi page of the same
family (list/auth/dashboard) at desktop + 390px in light and dark.

Page recipes (copy these structures; class maps in §2):

- **List page** (todos/notes): PageHeader (+primary action right) →
  composer/search card → `mt-3` list region (`#list`, HTMX swaps only this)
  of card rows → pill pagination.
- **Dashboard/home authed**: greeting PageHeader → stat row (real counts)
  → QuickCard grid. **Guest home**: wide container + marketing header;
  centered Orbit hero (announcement pill, 7xl headline with inline brand
  mark, subcopy, big pill CTAs, plain background — no glow) + static app
  mock window + QuickCard feature grid.
- **Auth**: OWN shell, never the guest marketing header — Layout renders no
  header (theme toggle in the top-right corner only), `<main>` is
  `flex min-h-screen items-center justify-center p-6`, card is
  `w-full max-w-[420px] rounded-3xl shadow-xl` with the brand centered in
  its header, `text-2xl` semibold title + muted description, pill fields
  with per-field errors, full-width primary pill; below-card switch link.
- **Detail/edit form**: `max-w-xl` column, PageHeader, card containing the
  form, primary+secondary pill actions row.
- **Settings/profile**: PageHeader → summary card → one card per form section.
- **Admin/data**: PageHeader → stat cards → one `bg-card` table/list card
  with `divide-border` rows, pill badges, success-dot verified state;
  wide tables wrap in `overflow-x-auto`.
- **Error**: centered stack (big `text-4xl` number, muted description,
  primary pill action, `max-w-sm` column). See `errors.templ`.

## 6. Verify before calling UI work done

```bash
make gen && make css && go vet ./... && go test ./...
```

Then via the dev lifecycle manager (`make dev-bg` / `dev-status` /
`dev-stop` — never raw `go run`), in the browser: console zero errors,
screenshot every touched page in light **and** dark (theme toggle) and at
360px, click/toggle every control (default/hover/focus/active/disabled/
empty states), and run the core flows JS-disabled (register → verify →
login → todos/notes CRUD → logout). A 422/200-fragment on failed
validation is expected, not an error. After any CSS/template change,
grep the BUILT `web/static/app.css` for every new utility class and
measure the affected computed spacing/size in the browser — a class
written in source is not proof it generated. The guard test
`TestNoTailwindClassesInGoSources` fails the suite if a utility string
reappears in hand-written Go sources.
