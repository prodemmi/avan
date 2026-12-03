# PRD: Avan Dashboard, Providers & Messaging API Overhaul

**Project path:** `/home/emad/Projects/Personal/avan/`
**Audience:** Implementing agent
**Status:** Ready for implementation

## 0. Instructions for the Agent

- Explore the codebase first (frontend, backend, DB schema/migrations, swagger/OpenAPI generation) before changing anything. Follow existing conventions.
- Work through the sections in the order of the **Suggested Implementation Order** (end of document); several items depend on each other (e.g. provider-level API keys, `/send` unification, load balancing).
- Every DB change needs a migration. Include data migration where existing data would otherwise be lost.
- Mark each requirement done only when its acceptance criteria are met. Report anything you could not complete or had to interpret.
- Where this PRD says "remove", remove the UI, API routes, services, DB usage, swagger docs and tests that belong to it (not just hide it).

## 1. Product Context

Avan is a business booking site's messaging system. It is **only a message sender**: businesses create workspaces, connect providers (SMS, email, Telegram, and potentially others), and send messages via API using API keys. Content authoring (such as message templates) is the business's responsibility, not this system's.

The target audience is Persian-speaking, so the product is **Persian (RTL) only**.

## 2. Goals

1. A consistent, compact, modern Persian dashboard.
2. A clean and secure API surface (single `/send`, richer `GET /messages/{id}`).
3. A professional provider load-balancing and fallback system with full delivery-attempt visibility.
4. Better security for secrets (provider credentials, API keys).
5. Remove features that don't belong to this system (templates, logs directory, multi-language, extra status endpoint).

## 3. Non-Goals

- Building message template management (removed on purpose).
- Supporting any language other than Persian.
- Changing business/booking logic outside the messaging system.

---

## 4. Requirements

### 4.1 Global UI / Design System

#### R-UI-1: IranSans font for the dashboard
- Use the IranSans font family from `src/public/fonts/iransans/ttf` for the whole dashboard (all text, inputs, buttons, tables, dialogs, tooltips).
- Declare via `@font-face` with the available weights found in that folder, with proper `font-display` and a sensible fallback stack.
- **Acceptance:** No element renders in a fallback font; Persian text and digits render correctly.

#### R-UI-2: More beautiful, compact design system
- Buttons, inputs, selects, cards, tables and spacing are currently too big. Create/refine a consistent design system using design tokens (spacing scale, font sizes, radii, shadows, colors) for both light and dark mode.
- Reduce default control heights and paddings (compact density), tighten table row height, and unify border radius and elevation.
- Components should share the same tokens (no one-off sizes).
- **Acceptance:** Visibly smaller and more refined controls across all pages; no layout regressions; light and dark modes both look consistent.

#### R-UI-3: Smaller dashboard welcome card
- Reduce the height/padding/typography of the welcome card on the dashboard so it takes noticeably less space and pushes real content higher.
- **Acceptance:** Welcome card is compact (single concise row/block), responsive on mobile.

#### R-UI-4: Persian only (remove multi-language)
- Remove the language switcher, i18n locale detection/routing, and all non-Persian locale files.
- Keep Persian strings (static Persian text is fine, or keep an i18n layer with only `fa` if removal is too invasive; prefer the simplest approach that leaves no dead language code).
- Force `dir="rtl"` and `lang="fa"` globally. Remove locale-dependent API/DB fields if they exist solely for multi-language.
- **Acceptance:** No language selector anywhere; app is fully Persian/RTL; no missing-translation keys visible.

#### R-UI-5: Remove "زمان و تاریخ" (Date & Time) settings
- Remove the "زمان و تاریخ" section from Settings (UI, API, DB settings, validation).
- Use sensible defaults everywhere: Persian (Jalali) calendar, `Asia/Tehran` timezone, 24-hour time.
- **Acceptance:** Section no longer exists; all dates render in Jalali with Tehran timezone by default.

#### R-UI-6: Remove "Logs" directory in Settings
- Remove the logs directory setting/section from Settings (UI, API, config handling).
- **Acceptance:** No reference to a configurable logs directory in UI or settings API.

#### R-UI-7: Workspace selector in header
- Replace the workspace list in the sidebar with a **select box (dropdown) in the header**.
- Dropdown shows the current workspace, lists all accessible workspaces, supports search if the list is long, and switching updates the whole app context (data, API keys view, etc.).
- Remove the workspace list from the sidebar.
- **Acceptance:** Workspace switching works from the header on desktop and mobile; selection persists across reloads.

#### R-UI-8: Confirmation dialogs
- Every destructive or important confirmation (delete, revoke, etc.) must use a proper in-app **confirm dialog (HTML modal)**, never the native `window.confirm`/`alert`.
- Dialog: clear title, description naming the target, confirm button (danger style for destructive), cancel button, keyboard support (Esc / Enter), focus trap, RTL.
- Implement as one reusable component/service.
- **Acceptance:** No native browser confirm remains in the codebase.

#### R-UI-9: Table detail actions in a left drawer
- In every table, row-level detail views and actions (view details, edit, etc.) open in a **left-side drawer** instead of separate pages/inline popups.
- The drawer shows full details and all available actions for that row (edit, delete via confirm dialog, copy, etc.).
- Build a reusable drawer component; apply it to all tables (providers, messages, API keys, workspaces, etc.).
- Note: in RTL the physical "left" drawer is required as specified by the owner; implement it on the left side of the screen explicitly.
- **Acceptance:** Every table row has a consistent way to open the drawer; all former row actions are reachable from it.

#### R-UI-10: Date range filters and Persian date-time picker
- Fix **all** date range filters across the app (including the one on the Analytics page): placement and alignment are currently poor.
- Place filters consistently in the page/table toolbar, aligned with other filters, responsive on mobile.
- Replace existing date inputs with a **real Persian (Jalali) date-time picker** (calendar popup, Jalali month names, Persian digits, week starting Saturday, time selection, range selection, quick presets like today / last 7 days / this month).
- Store/send values in a standard format (ISO 8601 UTC or Gregorian) to the API; only the display and picking are Jalali.
- **Acceptance:** One shared range-picker component is used everywhere; alignment is consistent; picks convert correctly to API params.

---

### 4.2 Developer Page (Swagger)

#### R-SW-1: Swagger layout and dark mode
- The Swagger UI on the dev page must be forced to **LTR** regardless of the app's RTL/Persian setting (wrap it and set `direction: ltr; text-align: left`).
- Fix colors and backgrounds in **dark mode**: operation blocks, models/schemas, tables, inputs, code blocks, modals, and response areas must have correct contrast and consistent backgrounds with the dashboard dark theme.
- **Acceptance:** Swagger is fully readable in both modes; no light-colored leftover panels in dark mode.

#### R-SW-2: Document all provider types for `/send`
- Swagger must explain **every provider type** supported by `POST /api/messages/send`, including how to use each (see R-API-3): required/optional fields, examples (request and response), and common errors.
- Use `oneOf`/discriminator or separate documented examples per provider type. Include a short "how to send" description per type and example `curl` requests.
- **Acceptance:** A developer can send a message with each provider type using only the Swagger page.

---

### 4.3 Settings & Security

#### R-SEC-1: API Security Policy inputs
- In Settings, the API Security Policy section currently uses JSON input fields, which is unusable.
- Replace each with simple **text inputs** (appropriate controls for the value type; for lists such as allowed IPs/origins, use a tag/line-based text input where entries are comma/newline separated).
- Validate on the client and server, show clear Persian error messages, and convert to/from the stored format internally.
- **Acceptance:** No raw JSON editors in this section; saving and loading round-trip correctly.

#### R-SEC-2: Encrypt provider secure fields in the database
- Encrypt all sensitive provider fields at rest (API tokens, passwords, secrets, bot tokens, SMTP passwords, etc.).
- Use authenticated encryption (e.g. AES-256-GCM) with a key from environment/secret configuration (never hard-coded or committed); design for key rotation (store a key version with each ciphertext).
- Decrypt only server-side at the moment of use. API responses and the UI must **never return secret values in plain text** (mask them, e.g. `••••1234`, and allow "replace" without revealing).
- Provide a **migration** that encrypts existing plaintext values.
- **Acceptance:** DB inspection shows no plaintext secrets; providers still work; edit forms don't leak secrets.

---

### 4.4 API Keys

#### R-KEY-1: API keys belong to providers, not workspaces
- Change the ownership model: API keys are scoped **per provider**, not per workspace.
- Update DB schema, migrations (map existing workspace-level keys to providers sensibly; document the mapping and what happens to keys that cannot be mapped), API endpoints, authorization checks, and UI (API keys are created and managed within the provider's context).
- Sending with an API key must only be allowed through the provider it belongs to.
- **Acceptance:** Keys are created, listed and revoked per provider; authorization respects provider scope; no workspace-level key flows remain.

#### R-KEY-2: Fix API key copy and one-time reveal
- Fix the broken copy-to-clipboard of API keys (handle clipboard API failures, insecure-context fallback, and show success/failure feedback).
- After creation, show the full key **only once** in a dialog with a copy button and a clear warning that it will not be shown again. After the dialog is closed, the key can never be retrieved (store only a hash; display a prefix/last 4 characters in tables).
- This is a highly sensitive value: never log it, never return it from list/detail endpoints.
- **Acceptance:** Copy works reliably; the key is visible only in the post-creation dialog; backend stores only a hash.

---

### 4.5 Remove Features

#### R-REM-1: Remove message templates
- Remove message templates from the system entirely: UI pages and menu items, API endpoints, services, DB tables/columns and references (add a migration), swagger docs, and tests.
- If `/send` or messages referenced a template ID, remove that and rely on direct content only.
- **Acceptance:** No template concept remains in code, DB schema, docs or UI.

#### R-REM-2: Remove `GET/POST /api/messages/{id}/status`
- Remove `/api/messages/{id}/status` (route, handler, service code, swagger, tests). Status is returned by `GET /api/messages/{id}` (see R-API-4).
- **Acceptance:** Endpoint returns 404; nothing in docs or code references it.

---

### 4.6 Messaging API

#### R-API-1: Merge `/send` and `/quick-send`
- Combine `/send` and `/quick-send` into a single `POST /api/messages/send`.
- Add a `quick_send` boolean to the request **body** to select the former quick-send behavior. Document precisely what `quick_send` does (e.g. synchronous or priority path) based on the existing quick-send implementation.
- Remove `/quick-send` (route, handler, swagger, tests). Update the frontend and any internal callers.
- **Acceptance:** One endpoint; behavior with `quick_send: true` matches the previous quick-send behavior.

#### R-API-2: `/send` must support multiple provider types
- `/send` request must adapt to the provider type, with typed, validated payloads. Minimum:

| Provider type | Fields |
|---|---|
| SMS | `recipient`, `text` |
| Email | `recipient(s)`, `title` (subject), `description` (body; plain/HTML), `attachments` (optional), plus other common email fields (cc/bcc/reply-to if the existing stack supports them) |
| Telegram | `recipient_id` (chat id), `description` (message text), `keyboards` (optional message keyboards) |

- Design it extensibly so that **any** future provider type can be added with its own payload schema (provider/channel type registry with per-type validation).
- Validate per type and return clear 4xx errors for missing or invalid fields.
- The provider is resolved from the API key's provider (R-KEY-1) and/or the load-balancing group (R-LB-*).
- **Acceptance:** Each provider type can be sent through `/send` with its own payload; invalid payloads are rejected with descriptive errors.

#### R-API-3: Document `/send` in Swagger
- See R-SW-2.

#### R-API-4: `GET /api/messages/{id}` returns everything
- Return **all data** about the message: id, type/provider, the full request payload (recipient, content, title, attachments metadata, keyboards, etc.), current status, timestamps (created/queued/sent/delivered/failed), chosen provider, API key reference (id/prefix only), `quick_send`, and the complete **delivery-attempt history** (see R-LB-4: each attempt's provider, error and timestamp).
- Never include secrets. Mask sensitive data where appropriate.
- Update swagger schema and the message detail drawer (R-UI-9) to display all of this.
- **Acceptance:** One call gives everything required to understand what happened to a message.

---

### 4.7 Providers: Professional Load Balancing & Fallback

#### R-LB-0: Problem statement
Currently there is a basic load balancing (a weight column in the providers table and an order field on the provider edit form). It is not flexible nor professional. We need weighted distribution, explicit fallback chains, retries, error tracking and visibility, for **any** provider type (SMS is just an example).

#### R-LB-1: Load balancing groups
- Introduce a **Load Balancing Group** (per provider type, within a workspace) containing 2+ providers.
- Each member has a configurable **weight** (relative traffic share) and **fallback priority/order**. Members can be enabled/disabled.
- Routing: choose a primary provider by weighted random (or weighted round robin) among healthy, enabled members.
- Remove the old standalone weight column in the providers table and the order field in the provider edit form; replace with the new group configuration (migrate existing weights/order into groups).

#### R-LB-2: Retry and fallback behavior
Example: 3 SMS providers (A, B, C). A message goes to A. If A errors, retry on A up to **N retries** (configurable per group/provider, default e.g. 3). If all retries on A fail, **fall back to the next provider** (by fallback order/weight) and apply the same retry policy there, until the message is sent or all providers are exhausted.
- Configurable: max retries per provider, retry delay/backoff, which errors are retriable vs. immediately fallback-worthy, max total fallbacks, overall timeout.
- Generic implementation: must work with any provider type through a common provider interface.
- Final failure (all providers exhausted) marks the message as failed with a clear reason.

#### R-LB-3: Attempt logging in the DB
- Persist every delivery attempt: message id, provider id, attempt number, started/finished time, outcome (success/error), **saved error details** (code, message, provider response), whether it was a retry or a fallback.
- Message records must carry summary counters: **total error count** and **fallback providers used count** (and which ones).
- **Acceptance:** For any message, the exact sequence of attempts and errors can be reconstructed from the DB.

#### R-LB-4: Messages table visibility
- In the messages table, show per-message: "X errors" and "Y fallback providers used" (with a tooltip or badge listing providers).
- The row's detail drawer (R-UI-9) shows the full attempt timeline with saved errors.
- Add filters: messages with errors, messages that used a fallback.

#### R-LB-5: Providers page with two tabs
- Providers page has two tabs:
  1. **Providers** — list/CRUD of providers (existing functionality, redesigned per R-UI-2).
  2. **Load Balancing** — shows a **graph** of the load-balancing topology (e.g. nodes for groups and providers, edges labeled with weight; fallback chain order visualized; health/status colors), and allows **creating and editing** groups, weights, fallback order and retry policy right there (inline or via the drawer, drag-to-reorder fallback order is a plus).
- The graph should be interactive (hover details, click a node to open its drawer) and support RTL/Persian labels and dark mode. use https://www.chartjs.org/ graph
- **Acceptance:** A user can fully configure and understand the load balancing from the Load Balancing tab alone.

#### R-LB-6 (nice to have): Provider health
- Track recent error rates per provider; temporarily deprioritize (circuit breaker) unhealthy providers and show state in the graph.

---

## 5. Cross-Cutting Requirements

- **Security:** no secrets in logs, responses, or client state; hashed API keys; encrypted provider fields; input validation on all new endpoints.
- **Backward compatibility:** provide migrations for DB changes. Breaking API changes are intentional (`/quick-send`, `/status`, template endpoints); update swagger and any internal clients.
- **Testing:** unit tests for routing/retry/fallback logic, encryption helpers and API key handling; integration tests for `/send` per provider type and `GET /messages/{id}`; basic UI tests/smoke checks where a test setup exists.
- **Accessibility and responsiveness:** all new UI (drawer, dialogs, picker, header select) is keyboard accessible and works on mobile.
- **Documentation:** update README/dev docs for new architecture (provider-scoped keys, load balancing, encryption key configuration).

## 6. Suggested Implementation Order

1. Foundation: R-UI-1, R-UI-2, R-UI-4, R-UI-5, R-UI-6 (font, design system, Persian-only, settings cleanup)
2. Reusable UI components: R-UI-8 (confirm dialog), R-UI-9 (left drawer), R-UI-10 (Jalali date-time picker), R-UI-7 (header workspace select), R-UI-3
3. Removals: R-REM-1, R-REM-2
4. Security: R-SEC-1, R-SEC-2
5. API keys: R-KEY-1, R-KEY-2
6. Messaging API: R-API-1, R-API-2, R-API-4
7. Load balancing: R-LB-1 → R-LB-5 (+ R-LB-6 if time allows)
8. Swagger: R-SW-1, R-SW-2 (finalize after API work)
9. Tests, docs, final QA across light/dark modes

## 7. Definition of Done

- All requirements above meet their acceptance criteria.
- No remaining references to removed features (templates, logs directory, `/quick-send`, `/status`, multi-language, date/time settings).
- Migrations run cleanly on an existing database.
- Tests pass; the app builds without errors or warnings related to the changes.
- A brief change summary lists what was done, any assumptions made, and any open questions.
