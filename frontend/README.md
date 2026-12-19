# TravelPaper 前端

React 19 · TypeScript (strict) · Vite 8 · Tailwind CSS v4 · React Router 8 · TanStack Query 5 · react-hook-form + zod · Vitest + Testing Library · MSW 3.

Specs this code follows: [`AGENTS.md`](../AGENTS.md), [UI spec](../docs/design/ui.md), [contract](../docs/contract/). When they disagree with this README, they win.

## Run

```sh
cd frontend
npm ci
npm run dev            # http://localhost:5173 — API mocked by MSW, no backend needed
VITE_MOCK=off npm run dev   # talk to the real backend on :8080 through the Vite proxy
```

The dev server proxies `/api`, `/auth`, `/mcp`, `/oauth`, `/.well-known` to `http://localhost:8080`.

Mock scenarios (to look at each page state in the browser), set in the devtools console and reload:

```js
localStorage.setItem('tp:mock-scenario', 'logged-out') // or 'empty' | 'error' | 'slow' | 'default'
```

In the 示例之旅, claiming **星原手作工坊** always races with 小禾 once, so you can see the version-conflict state.

## Checks (all must pass; CI runs them on every change under `frontend/`)

```sh
npx tsc -b
npm run lint          # ESLint: typescript-eslint, react-hooks, jsx-a11y, react-refresh, "no Chinese in JSX"
npm run format:check  # Prettier
npm test              # Vitest, jsdom, MSW
npm run build
```

## Layout

```
src/
  main.tsx              starts MSW in dev, renders <App>
  app/                  App, providers, query client, route table (routes.tsx), path builders (paths.ts)
  layouts/              RootLayout (480px column), BookLayout (loads book, bottom nav, no-access redirect)
  pages/<page>/         one folder per page: Page component, its sections, pure helpers, tests
  components/ui/        the shared components from ui.md §6 — import from '@/components/ui'
  api/                  fetch client, error type, query keys, one module per resource (hooks live here)
    types.ts            HAND-WRITTEN entity types from data-model.md — replaced by openapi types later
  lib/                  money.ts, time.ts, errors.ts (code → Chinese), small helpers
  copy/                 every user-facing Chinese string, one file per area
  mocks/                MSW handlers, in-memory db, the 示例之旅 fixture, scenarios
  styles/index.css      Tailwind import + design tokens (@theme)
  test/                 Vitest setup and render helpers
```

## Design tokens

`src/styles/index.css` defines the ui.md §3–§5 values in Tailwind's `@theme`, named by meaning. The default Tailwind palette is switched off, so only these exist:

| Purpose                        | Utilities                                                                                                   |
| ------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| page / card / borders          | `bg-ground` `bg-surface` `border-line` `border-line-strong` `border-divider` `bg-muted`                     |
| text                           | `text-ink` `text-ink-2` `text-ink-3`                                                                        |
| accent (links, selected, 应收) | `text-accent` `bg-accent` `bg-accent-soft` `text-accent-strong`                                             |
| 要处理 only                    | `text-attention` `bg-attention-soft` `bg-attention-faint`                                                   |
| 办完了 only                    | `text-done` `bg-done-soft`                                                                                  |
| 应付 / 删除                    | `text-payable` · `text-removed` `bg-removed-soft`                                                           |
| member avatars                 | `bg-member-0` … `bg-member-7` (via `lib/avatar.ts`)                                                         |
| type                           | `text-display` `text-title` `text-section` `text-body` `text-secondary` `text-label` `text-nav`             |
| shape / spacing                | `rounded-card` `rounded-control` `rounded-tag` `rounded-pill` · `px-page` `p-card` `gap-gap` `min-h-target` |
| numbers                        | `tabular` (tabular figures for times and money)                                                             |

**Fonts.** No web fonts and no CDN. The stack is `Inter` (only if installed locally) → the platform UI font (SF / Segoe) → `PingFang SC` / `Hiragino Sans GB` / `Noto Sans SC` / `Microsoft YaHei`. These are what Chinese phones already ship and render well; bundling Noto Sans SC would add several MB. The reader page title stack is `Noto Serif SC` → `Songti SC` / `STSong` / `SimSun`. Times and amounts use `tabular-nums`, which the system fonts support.

## How to add a page

1. **Route.** The route already exists in `src/app/routes.tsx` as a placeholder. Replace its `element` with your page. Build links with `routes.x()` from `src/app/paths.ts`, never by hand.
2. **Folder.** `src/pages/<page>/`: `<Page>Page.tsx` plus one file per section; pure logic (grouping, sorting, deriving) in plain `.ts` files with unit tests. Keep files under 800 lines, functions under ~50.
3. **Data.** Server data only through TanStack Query hooks in `src/api/<resource>.ts`, with keys from `src/api/keys.ts` (everything in a book starts with `keys.book(id)`). In-book pages read the overview with `useBook(useBookId())` — it is already cached by `BookLayout`. Never call `fetch` in a component. Types come from `src/api/types.ts`; if a field is missing, do not invent it — note it in your report / open a `contract` issue.
4. **Writes.** Follow `pages/today/useBookingRowActions.ts`:
   - send the version the user saw (`ifMatch`; the client refuses PATCH/DELETE without it);
   - on success show `useUndoToast().show({ message, onUndo })`, where undo reverts the returned `changeSetId` with `useRevertChangeSet`;
   - on `version_conflict`, show `<ConflictNotice>` with `err.details.current` and let the user pick — never silently overwrite;
   - any other error: a toast or inline message with `errorText(err)`.
5. **Copy.** Every Chinese string goes in `src/copy/<area>.ts` and is exported through `copy`. Parameterised strings are functions. ESLint fails on Chinese text in JSX. Short sentences, plain speech (product design §11).
6. **Errors.** Never render a backend `message`. Use `errorText(err)` / `<ErrorState error onRetry>`; codes map to Chinese in `src/copy/errors.ts`.
7. **States (ui.md §7), all required:**
   - loading → `<Skeleton>` blocks inside `<LoadingRegion>`, shaped like the page (no spinners);
   - empty → `<EmptyState>` with "让 AI 填" and "加一项";
   - error → `<ErrorState>` with 重试;
   - conflict → `<ConflictNotice>`;
   - no access / not found → `BookLayout` already redirects to `/`;
   - archived → `book.archived`: hide or disable every write control (the banner is in the layout).
8. **UI.** Use `@/components/ui` and the tokens. One primary button per screen. Every control ≥ 44px (`min-h-target`), keyboard reachable, labelled; state never by color alone (text or symbol too). Money via `<Money>` / `lib/money.ts`; dates and times via `lib/time.ts` in the **book's** timezone (`book.timezone`), never `new Date().toLocaleString()`.
9. **Mocks.** If your page needs an endpoint, add or extend a handler in `src/mocks/handlers/<area>.ts` that behaves like the contract (CSRF check, `If-Match`, `X-Change-Set`, error envelope via `apiError`), and keep the fixture fictional (示例之旅 only — never real trips, places, names or orders).
10. **Tests.** Render through the whole app with `renderApp(path)` from `src/test/render.tsx` (real routes, providers and MSW; db reset before each test). Cover: the happy path, each state above, and every write (including its undo and a conflict if the entity is versioned). Query by role and accessible name. Override a handler for one test with `server.use(...)`.

## Mock API

`src/mocks/` covers the milestone-1 endpoints of `docs/contract/api.md`: `/me`, `/me/attention`, `/auth/dev-login`, `/auth/logout`, books (list, create, overview, patch, archive), members, invite, `/invites/{token}`, days, items (CRUD + move), legs (upsert, patch, delete), bookings (CRUD + claim / unclaim / mark-booked), changes (list, detail, revert, confirm, discard) and trash. Writes check the CSRF header and versions, return `X-Change-Set`, and can really be reverted.
