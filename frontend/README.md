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

To see 今天 on the road or after the trip, pin the day of the trip (0 = the first day; the mock and the pages share the clock):

```js
localStorage.setItem('tp:mock-trip-day', '1 16:00') // or '-1' (the day before) | '4' (going home) | '5' (back); remove to unpin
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
  layouts/              RootLayout (480px column, or wide), BookLayout (loads book, bottom nav, no-access redirect)
  pages/<page>/         one folder per page: Page component, its sections, pure helpers, tests
  features/<area>/      logic and pieces two or more pages share (see below)
  components/ui/        the shared components from ui.md §6 — import from '@/components/ui'
  api/                  fetch client, error type, query keys, one module per resource (hooks live here)
    types.ts            HAND-WRITTEN types from data-model.md / api.md v0.2 — replaced by openapi types later
  lib/                  money.ts, time.ts, errors.ts (code → Chinese), attention.ts, small helpers
  copy/                 every user-facing Chinese string, one file per area
  mocks/                MSW handlers, in-memory db, the 示例之旅 fixture, scenarios
  styles/index.css      Tailwind import + design tokens (@theme)
  test/                 Vitest setup, render helpers, viewport switch, 示例之旅 helpers
```

### Where shared code goes

**A page folder never imports from another page folder.** ESLint enforces it (`no-restricted-imports` on `src/pages/**`), and shared code never imports from `pages/` either; only `app/routes.tsx` does. When a second page needs something:

- a presentational piece with no domain logic → `components/ui/` (and the list below);
- a hook, helper or page-shaped piece about one area → `features/<area>/`;
- a pure helper with no React → `lib/`.

Today `features/` holds: `auth/DevLoginForm` (我的旅书, 邀请, 开一本), `bookings/useBookingRowActions` (今天, 预订清单), `changes/revertMessage` (every undo toast), `itinerary/ItinerarySkeleton` (行程, 这一天怎么走), `ledger/` (账本, 退税, 行程, 预订清单): `engine/` — the money rules as pure functions (convert then split, remainders by join order, balances, fewest transfers, refund estimates; the mock backend computes with them too), `sheet/useExpenseSheet` — the 记一笔 sheet any page can open, `useUndo`.

Added with 今天 (路上 / 回来后): `features/onTheRoad/` — the 记一笔 · 拍一张 buttons `BookLayout` shows on every book page during the trip (拍一张 uploads into my 待整理 through `useInboxCapture`, with progress and failures above the buttons; the buttons, the 记一笔 sheet and 今天's cover load in their own chunks, so the entry chunk stays under Vite's 500 kB warning — keep anything with forms or uploads out of `BookLayout`'s and 今天's static imports), and `features/ledger/taxRefund/` — the "出境前先办退税" block shared by 今天 and 退税.

**Today.** Never decide today with `new Date()`: use `todayIn(book.timezone)` / `clockIn(...)` from `lib/time.ts` and `bookToday(book)` from `lib/phase.ts`. They read `lib/clock.ts`, which tests pin with `setToday(date, 'HH:MM')` from `src/test/today.ts` (the mock backend reads the same clock, so its `phase` agrees).

Milestone 4 adds `attachments/` — `<Attachments target attachmentIds>` (the files on an expense, booking or item, read one by one from the entity's `attachment_ids` — there is no list endpoint; add, view, remove), `inboxAttention` (words and link for the `inbox_pending` 提醒), `useUploads` (checked, one-at-a-time uploads with progress and retry), `useInboxCapture` / `<InboxCapture>` (a file selection straight into my 待整理, for the 拍一张 button), `AuthImage` (pictures read through the authenticated `/thumb` and `/content`, shown from a blob), `useOpenAttachment` (image viewer with zoom; PDFs in a new tab) — and `photos/` — `<PhotoSlot>` plus `BookCover`, `DayPhoto`, `ItemPhoto` (up to 6 配图 per target from its `photo_ids`, each with its credit; add, remove, 设为主图 through the target's own PATCH; a credit is required, an HTTPS address too unless the picture is your own). Upload tests call `useFetchUploads()` from `features/attachments/testUtils.ts`: jsdom's XMLHttpRequest goes around MSW.

Milestone 3 adds to `features/`: `changes/describe` (how a change, its fields and its actor are worded — 动态 and 历史), `history/snapshotName` (names automatic versions from their cause), `ai/ConnectAiLine` (where my AI stands with a book — 开一本, and any page that invites connecting).

## Shared components (`@/components/ui`)

| Component                                               | What it is                                                                                                                                                                                                      |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Button`, `ButtonLink`, `buttonClass`                   | ui.md §6 buttons: `primary`, `accent`, `secondary`, `accent-outline`, `link`; `pill`, `block`; `busy` while its request is on the way (disabled, `aria-busy`, three dots) — give it to every button that writes |
| `Card`, `CardRow`                                       | white card with border; `as`, `padding`                                                                                                                                                                         |
| `PageHeader`, `SectionHeading`                          | page title with back link / eyebrow / action; section title with an aside                                                                                                                                       |
| `BackLink`                                              | the 返回 link `PageHeader` uses, for pages without one: always a fixed place one level up, never `history.back()`                                                                                               |
| `ShareLink`                                             | 分享… (system share sheet, where there is one) and 复制链接 with the outcome in words — every link meant for someone else                                                                                       |
| `StatusTag`                                             | small label; tones `attention` `done` `accent` `removed` `neutral` (text always carries the meaning)                                                                                                            |
| `Banner`                                                | the archived banner                                                                                                                                                                                             |
| `BottomNav`                                             | 今天 / 行程 / 账本 / 旅书. 今天 also lights for 动态, 历史, 待整理; 行程 for every day, 这一天怎么走 and 预订清单                                                                                               |
| `BottomSheet`                                           | modal sheet with title, focus trap, Escape, optional footer                                                                                                                                                     |
| `UndoToastProvider`, `useUndoToast`                     | the "… · 撤回" toast; after 撤回 it says 正在撤回… until the result toast replaces it                                                                                                                           |
| `ConflictNotice`                                        | version conflict: who changed it, their version, 用对方的 / 还是用我的                                                                                                                                          |
| `EmptyState`, `ErrorState`, `Skeleton`, `LoadingRegion` | the ui.md §7 states; pass `onRetry={() => q.refetch()}` (return the promise) so 重试 shows it is working                                                                                                        |
| `Field`                                                 | label + control + hint + error. Children get `{ id, aria-invalid, aria-describedby }` to spread on the control: `{(f) => <input {...f} className={inputClass} {...register('x')} />}`                           |
| `FieldGroup`                                            | a fieldset with a visible legend and a linked hint / error, for several fields or choices                                                                                                                       |
| `Choice`                                                | a 44px radio or checkbox chip                                                                                                                                                                                   |
| `inputClass`, `textareaClass`                           | the input, select and textarea styles (orange border while `aria-invalid`)                                                                                                                                      |
| `Switch`                                                | on/off with label and description                                                                                                                                                                               |
| `Money`, `MoneyRange`                                   | amounts; pass the `book` (or `{ local_currency, settle_currency }`) so yen and yuan get `¥` or `JP¥` / `CN¥`                                                                                                    |
| `DateStrip`                                             | row of days; roving tabindex; scrolls sideways and keeps the selected day in view on long trips                                                                                                                 |
| `TimelineRow`                                           | one item of a timeline; `selected`, `hints` (check hints under the row), `timeHint`, `as="li"`, `density`; a string `note` keeps its line breaks and folds when long                                            |
| `NoteText`                                              | a free-text note: line breaks kept, a long one folded to four lines with 展开全文 (`NoteBody`/`NoteToggle`/`useNoteFold` when the toggle must sit elsewhere)                                                    |
| `LegConnector`                                          | a leg between two items; marks per-person costs (`perPerson` slot) and takes an `action`                                                                                                                        |
| `DiffRow`, `DiffList`                                   | one line of a comparison or change set: `add` `remove` `modify` `move`, fields old → new, optional `by`, `select`, `onRestore`                                                                                  |
| `MemberAvatar`, `AvatarStack`, `Figure`, icons          | people, images with source, the SVG icons                                                                                                                                                                       |

## Home-screen app (iOS 添加到主屏幕)

The owner mostly opens 旅书 from the iPhone home screen: full screen, no Safari bars, so no back, reload, address bar, share or print menu. `public/manifest.json`, the icons in `public/icons/` and the `apple-*` meta in `index.html` make it installable; the status bar style is `default` (the page starts below it; `black-translucent` would force white status-bar text on our light ground). Every page must therefore:

- keep fixed and sticky things clear of the home indicator with `env(safe-area-inset-bottom)` (the bottom nav, floating buttons, the undo toast and sheets already do); heights in `dvh`, never `vh`;
- have a visible way back (`PageHeader backTo` or `BackLink`) to a fixed parent, which also works when the page was opened straight from a link;
- give links for others a `ShareLink`, printable pages a print button, and open outside links with `target="_blank"` (they then open over the app, not instead of it).

Only in the home-screen app (`lib/standalone.ts`, CSS `@media (display-mode: standalone)` in `styles/index.css`): no rubber-band past the page ends, no tap flash / text selection / callout menu on controls, and pull down at the top to fetch everything again (`app/PullToRefresh.tsx`). Returning to the app refetches stale data (TanStack Query's `refetchOnWindowFocus`). A page that fails to draw shows `app/AppErrorPage.tsx` with 重新加载.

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

1. **Route.** Add it to `src/app/routes.tsx` (every route of ui.md §1 is a real page now; anything else is 找不到这一页), loaded with `page(() => import(...), 'XPage')` and `lazyPage(...)` like the others (only 我的旅书 and 今天 are in the first chunk). A page that needs the wide two-column shell sets `handle: { layout: 'wide' }`. Build links with `routes.x()` from `src/app/paths.ts`, never by hand.
2. **Folder.** `src/pages/<page>/`: `<Page>Page.tsx` plus one file per section; pure logic (grouping, sorting, deriving) in plain `.ts` files with unit tests. Keep files under 800 lines, functions under ~50. Nothing in it is imported by another page; see "Where shared code goes".
3. **Data.** Server data only through TanStack Query hooks in `src/api/<resource>.ts`, with keys from `src/api/keys.ts` (everything in a book starts with `keys.book(id)`). In-book pages read the overview with `useBook(useBookId())` — it is already cached by `BookLayout`. Never call `fetch` in a component. Types come from `src/api/types.ts`; if a field is missing, do not invent it — note it in your report / open a `contract` issue.
4. **Writes.** Follow `features/bookings/useBookingRowActions.ts`:
   - send the version the user saw (`ifMatch`; the client refuses PATCH/DELETE without it);
   - on success show `useUndoToast().show({ message, onUndo })`, where undo reverts the returned `changeSetId` with `useRevertChangeSet` and words the result with `revertMessage` (`features/changes`), which says when some or all of it was skipped;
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
8. **UI.** Use `@/components/ui` and the tokens. One primary button per screen. Every control ≥ 44px (`min-h-target`), keyboard reachable, labelled; state never by color alone (text or symbol too). Forms use `Field` / `FieldGroup` / `Choice` and `inputClass`. Money via `<Money book>` / `formatMoney(m, book)`, typed amounts via `parseMoney(text, currency)` (exact, no floats) and `moneyInputText` — never decide a currency symbol in a page. Dates and times via `lib/time.ts` in the **book's** timezone (`book.timezone`), never `new Date().toLocaleString()`.
9. **Mocks.** If your page needs an endpoint, add or extend a handler in `src/mocks/handlers/<area>.ts` that behaves like the contract (CSRF check, `If-Match`, `X-Change-Set`, error envelope via `apiError`), and keep the fixture fictional (示例之旅 only — never real trips, places, names or orders).
10. **Tests.** Render through the whole app with `renderApp(path)` from `src/test/render.tsx` (real routes, providers and MSW; db reset before each test). Cover: the happy path, each state above, and every write (including its undo and a conflict if the entity is versioned). Query by role and accessible name. Override a handler for one test with `server.use(...)`.
    - Every test starts on a **390px phone**. For the desktop layout call `setViewport(1280)` from `src/test/viewport.ts` (it answers `matchMedia` `min-width` / `max-width` queries and notifies listeners). `window.scrollTo` is stubbed in setup.
    - `src/test/sampleData.ts` has `tripDay(n)`, `dbItem(title)`, `editedByOther(title, patch)` for the 示例之旅.
    - Something that disappears after a request or an animation (a sheet closing after save, a row after delete): `await waitFor(() => expect(...).not.toBeInTheDocument())`, never a bare `expect` right after the click.

## Mock API

`src/mocks/` covers the milestone-1 endpoints of `docs/contract/api.md`: `/me`, `/me/attention`, `/auth/dev-login`, `/auth/logout`, books (list, create, overview, patch, archive), members, invite, `/invites/{token}`, days, items (CRUD + move), legs (upsert, patch, delete), bookings (CRUD + claim / unclaim / mark-booked), changes (list, detail, revert, confirm, discard) and trash. Writes check the CSRF header and versions, return `X-Change-Set`, and can really be reverted.

Milestone 2 adds the ledger (`handlers/ledger.ts`, `ledger.ts`, `expenseRules.ts`, `fixtures/sampleLedger.ts`): expenses (CRUD, filters), balances, settlement, transfers (mark / confirm / take back), rates, budget, the tax-refund list, and `record_expense` on mark-booked. Someone else's personal expenses never come back, not even in 动态. In the 示例之旅, 1 JPY = 0.0485 CNY, one expense is in USD with no rate (not convertible), and one tax refund is ¥800 below the shop-day threshold.

Also mocked: `/me/attention` computed from the db (my bookings due within 7 days, transfers waiting for me, my AI's held changes, two-person requests waiting for my yes), the book settings endpoints (`handlers/settings.ts`: rename / leave / removal and deletion with their approvals, restore, `PUT /invite`), paged expenses (`cursor`, `limit`) and `expenses.csv` (`mocks/ledgerCsv.ts`). Day edits are change-set operations (`entity: "day"`, `entity_id: null`, `date`), and the trash restores by deletion id.

Milestone 4 adds attachments (`handlers/attachments.ts`, `attachments.ts`, `fixtures/sampleAttachments.ts`): upload (multipart, kept in memory), inbox, list by target, file, delete (trash, undoable), `/content` and `/thumb`, and `/photos` with a required source. Fixture files are generated few-pixel PNGs and a blank PDF. Someone else's inbox and someone else's personal receipts never come back, not by id, in 动态 or in the trash. In the 示例之旅, 阿树 has two pictures waiting, 小禾 one (invisible to 阿树), day 1 has a 配图 and the 特急 has a PDF ticket.

Milestone 5 adds the 旅书 (`handlers/bookReader.ts`, `handlers/bookPages.ts`, `publicBook.ts`, `exportBook.ts`, `fixtures/sampleBook.ts`): pages (CRUD, move, trash), journals (each person writes only their own), share settings and `GET /public/books/{token}`, built field by field from a whitelist (`publicBook.test.ts` plants confirmation numbers, a personal expense and attachment ids and checks none come out), and the Markdown / zip export. In the 示例之旅 the read-only link is on at `/s/sample-share-token`. `features/book/` holds the reading view shared by the in-app 旅书 and the public page, and the Markdown subset renderer (`Markdown`, never HTML).

After the merge of milestones 3–5: the link serves 配图 under its token (`/public/books/{token}/photos/{id}`, only those the payload shows; external ones only with `include.external_photos`, never a withheld stay's); the zip carries `attachments/` with what the viewer may see; the in-app 旅书 reads its pictures with the session (`ReaderImageContext` gives `ReaderFigure` an `AuthImage`). A day's 配图 is a `day` operation; compare and restore cover days' own fields and pages. Someone else's personal expense and its receipts stay out of the trash too, even after the expense is deleted. `mocks/crossPrivacy.test.ts` and `mocks/compareDaysPages.test.ts` hold these cross-feature cases; `app/crossLinks.test.tsx` the links between features.

Milestone 3 adds history and AI connections (`handlers/history.ts`, `handlers/ai.ts`, `compare.ts`, `history.ts`, `fixtures/sampleHistory.ts`): snapshots keep real content (the fixture's are rebuilt by undoing the change history after them), comparisons are computed by entity id with the change set behind each difference, and restoring one difference, a group or a whole version is a new change set that can be reverted. `Book.baseline` and `Day.drift` are computed against the 定稿. Confirming a held group checks each operation's version and reports the skipped ones. In the 示例之旅, the 定稿 is 2 days old and 6 differences behind (5 by 小禾's AI); 阿树 has two AI connections (Claude, which can write, and a read-only 灯塔笔记).
