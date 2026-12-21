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
localStorage.setItem('tp:mock-scenario', 'logged-out') // or 'empty' | 'error' | 'slow' | 'departures' | 'default'
```

To see 今天 on the road or after the trip, pin the day of the trip (0 = the first day; the mock and the pages share the clock):

```js
localStorage.setItem('tp:mock-trip-day', '1 16:00') // or '-1' (the day before) | '4' (going home) | '5' (back); remove to unpin
```

To see 今天's cover, give the book a drawn one (a very bright, a very dark or a busy picture, generated in `mocks/fixtures/sampleCovers.ts`, never a real photo); the tests use the default, no cover:

```js
localStorage.setItem('tp:mock-cover', 'bright') // or 'dark' | 'busy'; remove for no cover
```

The home-screen app has its own storage and no console. There, set them on the dev server instead; they win over what is stored:

```sh
VITE_MOCK_SCENARIO=slow VITE_MOCK_TRIP_DAY='1 16:00' VITE_MOCK_COVER=busy npx vite --host 127.0.0.1 --port 5211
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
  app/                  App, providers, query client, route table (routes.tsx), path builders (paths.ts);
                        sw/ the service worker and its page side, offline/ what starts it (README "Offline")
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

Added with 今天 (路上 / 回来后): `features/onTheRoad/` — the 记一笔 · 拍一张 buttons `BookLayout` shows on every book page during the trip (拍一张 uploads into my 待整理 through `useInboxCapture`, with progress and failures above the buttons; the buttons, the 记一笔 sheet, 今天's cover and its 邀请 sheet load in their own chunks, so the entry chunk stays under Vite's 500 kB warning — keep anything with forms or uploads out of `BookLayout`'s and 今天's static imports; `package.json` has `"sideEffects": ["*.css"]` so that importing one thing from a barrel such as `@/components/ui` does not pull the whole barrel into the entry), and `features/ledger/taxRefund/` — the "出境前先办退税" block shared by 今天 and 退税.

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
| `BottomNav`                                             | 今天 / 行程 / 账本 / 图册 / 旅书 (five, one line down to 320px). 今天 also lights for 动态, 历史, 待整理; 行程 for every day, 这一天怎么走 and 预订清单                                                         |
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

## Fast on a weak network

The owner opens the app from the home screen, often on a slow connection. Four things make it feel instant; keep them working when adding pages.

**Answers kept on the device** (`app/localCache/`). The TanStack Query cache is written to IndexedDB (`travelpaper` / `kv`, one entry) through `@tanstack/query-persist-client-core`, at most once a second and when the app goes to the background. On start it is restored before the first draw (given up after 600 ms), so the last content shows at once and is refetched behind it; `app/FreshnessNote.tsx` says 正在更新 while answers from an earlier visit are being refetched, and 没连上网络 with 重试 when that fails.

- _What is kept:_ only what `localCache/policy.ts` allows, and only successful answers — `me`, 和你有关, the book list, a book's overview, days, bookings, members, the ledger's answers, pages, journals, snapshots, 动态 and 等确认. Not kept: the public read-only page, invites, share settings, attachments and the 待整理 list (private files; images are never stored, only their ids), AI connections, the trash, comparisons, one change set. `csrf_token` is removed before writing. Add a key to the allowlist only for data that is the member's own view of the book and holds nothing secret-like; the `it.each` table in `freshness.test.ts` lists each decision.
- _When it is dropped:_ on logout (`me` becomes empty), when `me` answers with someone else (the whole cache is reset, the stored copy removed, the last book forgotten), when the API types change (`__CACHE_FORMAT__`, a hash of `src/api/*types*.ts` and `schema.gen.ts` made by `vite.config.ts`, is the buster — not the build id, so an update that takes over while offline keeps the trip), after 7 days, and on any storage error (the app then works as before, without a copy). Answers stay in memory as long (`GC_TIME`, 7 days), so days spent offline do not drop the pages nobody opened. Every start asks `/me` again (`app/launch.ts`) before trusting the copy; a stored copy is written only while `me` is known and belongs to that person. `localCache.test.ts` covers each case.
- _Service worker:_ see "Offline" below. It keeps code, never answers: the cache sits under TanStack Query, not under `fetch`.

**Prefetch** (`app/prefetch.ts`, `app/prefetchData.ts`, `app/usePressPrefetch.ts`). Inside a book, when the browser is idle, the 5 tabs' code and first-screen data are fetched; 和你有关 and the bookings are asked for together with the overview. Pressing any in-app link (`pointerdown`, or focus) fetches its page's code and data before the tap ends. With Save-Data or a 2g connection only code is fetched on press, and the idle prefetch is skipped (iOS Safari does not report either, so there it always prefetches). A tab whose first screen needs data must list it in `prefetchData.ts` (`prefetch.test.ts` checks the patterns line up).

**Page transitions** (`app/router.ts`, `app/pageTransitions.ts`, `app/pagePlaces.ts`, CSS in `styles/index.css`). Where the browser has View Transitions (Safari 18+), a navigation runs inside `document.startViewTransition` and `html[data-nav]` says which kind: `forward` (into a subpage: slides in from the right), `back` (out of it, by the back link, 返回 or history), `tab` (between tabs or books: a 150 ms cross-fade). Elsewhere pages just switch. The animations last at most 220 ms, never take input (`::view-transition { pointer-events: none }`) and are off under reduced motion. After an iOS edge swipe back the system has already animated, so ours is skipped. Fixed things that must not slide with the page carry their own `view-transition-name` (the bottom nav: `tp-bottom-nav`, the 记一笔 · 拍一张 buttons: `tp-on-the-road`); give one to any new fixed bar. To change how a kind looks, edit the `html[data-nav='…']` rules; to make a new route count as a tab root or a subpage, edit `placeOf` in `pagePlaces.ts` (tested in `pagePlaces.test.ts`).

**Item detail** (`pages/itinerary/ItemDetail*.tsx`, `detailFacts.ts`, words in `copy/itemDetail.ts`, outside `copy` because only the lazy itinerary shows them). A row of the timeline opens `/b/:bookId/days/:date/items/:itemId` (`routes.item`): read first, edit second, because the content mostly comes from the AI and people on the way come to look. It is a child route of the day, so the same page draws it: on a phone a page of its own (pushed `forward`, closed by 返回这一天, the back swipe or the back button; a reload stays on it; it reads the cached day, so it opens offline), from 1024px the right column beside the day. Top to bottom: the 配图 (main one first, swiped sideways, each full screen; nothing when there is none), type / 重点 / booking tags, title, day and time; 在地图中打开 (only the place's own `maps_url`, never a link we build) and 看凭证 (one voucher opens at once, more scroll to them); the place with its address and 复制地址; by type the stay (in, out, room, confirmation no.) or the transport (service, times, seats, people, fare, numbers); the booking (who, due, free cancellation, paid, code — codes can be copied); 凭证 — the booking's and the item's files, opened full screen or as PDF, kept on the phone like any voucher, with 拍一张 / 选文件 (a new one goes to the booking when there is one, else to the item); note with its paragraphs, links, estimate, the way on to the next stop, and 记这一项的花费. Every block is drawn only when it has something, so a half-filled item never says 未填写. 编辑 (top right, not for an archived book) opens the existing editor: over the detail in a sheet on a phone, in the column on a wide screen; it is `?edit=1`, replaced in place. `?item=new` still opens the editor for a new item; old `?item=<id>` links go to the detail. An item no longer on that day goes back to the day.

**Inside the itinerary** (`pagePlaces.ts`, CSS next to the page rules). Another day slides only `.tp-day-content` (the day's head and timeline) by date — `day-forward` from the right for a later day, `day-back` from the left for an earlier one, also on history back and forward — while the header, the date strip and the bottom bar stay; on a wide screen another item only cross-fades `.tp-item-panel` (`panel`). Both names are set only during those transitions (`html[data-nav^='day-'] .tp-day-content`), so the blocks never move on their own in other transitions; the reduced-motion rule and the iOS edge-swipe skip cover them like the rest. Sheets keep their own open / close animation.

**今天's cover** (`pages/today/TodayFrame.tsx`, `todayHero.css`). A book with a cover gets it as the header's background: full width of the column, `clamp(264px, 40svh, 340px)` tall, sharp under the header, then three masked `backdrop-filter` blurs (3, 8, 18 px) and a fade into the ground, so the headline starts on the faded part. CSS only; the box is drawn from the overview at once (also by `TodaySkeleton` when the overview is known), with a tint until the small preview and then the full picture fade in (`features/photos/CoverImage`, lazy). Header text is white over a dark scrim, its actions are frosted pills. The credit and every cover action sit in a sheet behind 换封面 (`CoverSheet`: the same `PhotoSlot`). No blur without `backdrop-filter` or with reduced transparency; not printed. It has no `view-transition-name`: it slides and fades with the page.

**Coming back.** The last book is remembered (`lib/lastBook.ts`); opening the home-screen app at `/` goes straight to its 今天, and to 我的旅书 when the book is gone or I left it. 今天's header has 我的旅书 to go back. Scroll positions are restored on back (each tab's first screen keeps one position); tapping the current tab again scrolls to the top.

## Offline

The home-screen app works with no network at all: it opens, shows what was loaded before, opens booking vouchers, and records expenses to send later. Everything else that writes says 「没有网络，这一步需要联网。」 (`lib/errors`; mutations use `networkMode: 'always'` so they never wait silently).

**Service worker** (`app/sw/`). Hand-written, about 4 kB, no Workbox (it would bring a runtime and conventions for the four things we need: precache, shell, update, kill). `worker.ts` is built on its own into `dist/sw.js` by the `offlineShell` plugin in `vite.config.ts`, which takes the file list from what Vite wrote (`precache.ts`: `index.html`, every JS and CSS chunk — so any page opens offline —, the icons, `manifest.json`; never `sw.js`, source maps or MSW) and a version hashed from it.

- _Routing_ (`routing.ts`, a pure function, `routing.test.ts`): a file of this build → from the cache; an in-app address opened as a page → the cached `index.html`; **anything else is not touched** — `/api/**` (data is the query cache's job), `/auth/**`, `/oauth/**`, `/mcp`, `/.well-known/**` (also as page loads), every non-GET, other origins, files of other builds, `sw.js`. Public share pages get the shell like any page; their data is `/api` and never cached.
- _Strategy:_ cache first for the shell and chunks — instant on a weak network. It cannot trap anyone on an old version: the files of one version are cached and served together, a new version installs in the background (`reload` past the HTTP cache; one failed file fails the install and the old version stays), and it takes over at the next cold start or on 「有新版本 · 刷新」.
- _Update flow_ (`register.ts`, `boot.ts`, `app/offline/UpdateBar.tsx`): the page checks for a new worker at launch and when it comes to the front (at most every 30 min). When one is installed and waiting, a small pill says 「有新版本 · 刷新」 (sheets cover it); only a tap reloads. At the next start, before anything is drawn, `boot.ts` tells the waiting worker to take over and reloads once — the only moment nobody types or has a sheet open; not while offline, and never twice within 30 s. On activate the worker deletes every other `tp-shell-*` cache. If another tab switched versions, this one shows the pill too.
- _Kill switch_, three ways: (1) the server stops serving `/sw.js` (404): at the next launch with a network every phone unregisters the worker and deletes its caches (`register.ts`); (2) build with `VITE_SW=off`: `sw.js` becomes a worker that removes itself and its caches; (3) `index.html` counts starts that never drew a screen (`tp:boot-fails`, cleared by `boot.ts`); after three in a row, with a network, it drops the worker and loads from the server. None of them touches the outbox or the kept vouchers. `vite dev` serves the same self-removing worker at `/sw.js` and removes ours on start, so an old preview build cannot haunt the dev server; the worker never runs under `vite dev` (HMR) and MSW's dev worker keeps its scope.
- _iOS:_ relies on Safari 16.4+ service workers in home-screen apps; no Background Sync there (the outbox sends while the app is open: at start, on `online`, on coming to the front, on 现在同步, on a timer). Home-screen apps are not under Safari's 7-day storage cap ([WebKit, 2020](https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/)); the app asks `navigator.storage.persist()`, which WebKit grants by heuristics such as being on the home screen, and which exempts it from eviction; Cache Storage and IndexedDB count toward the origin quota ([WebKit, 2023](https://webkit.org/blog/14403/updates-to-storage-policy/)).
- _Backend wish:_ `Cache-Control: no-cache` for `/`, `index.html` and `sw.js`, `immutable` for `/assets/*` (today `http.ServeContent` sets none).

**Reading offline.** Inside a book, with a network and nothing else to do, `app/warmBook.ts` fetches the whole book two requests at a time — overview, bookings, members, the ledger, 旅书 pages, every day and its 手记 — and the vouchers, at most once per book every 2 hours and never with Save-Data or 2G (`app/prefetch.ts` starts it after the tabs). The query cache keeps it all (above). A request with no answer is retried, slower and slower (`queryClient.ts`), so a page keeps showing its copy (FreshnessNote: 没连上网络 · 重试) instead of an error. A page whose data was never loaded says 「这一页还没存到手机里，连上网络后会自动加载。」 (`LoadingRegion`, after 400 ms, whenever `lib/network` says the server cannot be reached: the browser is offline or the last request got no answer). One quiet line on top of the bottom tabs (`app/offline/NavStatus.tsx`) says 离线 and how many expenses wait, with 现在同步.

**Vouchers** (`features/vouchers/`). For the bookings and the itinerary items of a book I open (the items of the days already in the cache — the warm-up reads them all first), each `role: voucher` attachment is kept in Cache Storage (`tp-vouchers`): its preview, and the file itself (full picture or PDF) when at most 8 MB, everything under 60 MB (books not opened for longest give way, the current one never). Already kept bytes are not fetched again (an attachment never changes). They belong to the person who fetched them: reads check the owner, and the store is wiped the moment someone else or nobody is logged in; a voucher no longer on any booking is deleted. Never kept: 待整理, receipts (other people's personal receipts must not sit on my phone, mine are not needed at a counter), 配图, anything from a public page. `api/attachments` asks this store first for a file and after the network for a description (`setLocalAttachments`), so `Attachments`, the viewer and PDFs work offline; a kept voucher's tile says 「已存到手机」.

**Outbox: 记一笔 without a network** (`features/outbox/`). Only expenses are kept for later. `createOrQueue` sends a new expense with an `Idempotency-Key`; when the browser is offline, there is no answer, the server has trouble (5xx, 429) or no answer comes within 8 s, the expense goes into IndexedDB (`travelpaper-outbox`) under that same key, and the sheet says 「已记下 · 待同步」 (with 撤回这笔). A receipt photographed with it is kept too (as bytes, up to 10 MB; bigger: the sheet says to add it later). A refusal (4xx) is shown in the sheet as before. In the 账本 the item appears under 还没同步 tagged 待同步 / 正在同步 / 没记上 / 请核对, and my balance says how many are not counted, with an estimate from the client engine (`estimate.ts`, marked as one).

- _Never twice:_ every try of an item uses its key and the exact same body; the server returns the first result for 24 hours (api.md 幂等, `backend/internal/changes/execute.go`). A try that may have arrived more than 23 hours ago is not repeated on its own: the item becomes 请核对 and the person decides.
- _Never lost:_ only a success removes an item. A refusal keeps it as 没记上 with the reason (改一改 opens 记一笔 on it, 丢掉这笔); a 401 keeps everything and waits for the same person to log in again; no answer waits and tries again (5 s … 5 min). Items go in order. Web Locks keep two tabs from sending at once (the key would make it harmless anyway).
- _Whose:_ an item belongs to the person who recorded it and the book. Only the person logged in sees and sends theirs; another person's stay on the phone untouched (the login page says only that some wait). Items of a book I can no longer open (I left, was removed, or it was deleted) are refused for good: 我的旅书 lists them under 发不出去的账, each with 丢掉这笔 (`pages/home/UnreachableOutbox.tsx`, its own chunk, loaded only while some of mine wait and the book list is from this launch). Logging out with unsent items warns 「还有 N 笔账没同步，退出后会丢失。」 and discards them only on 仍然退出. Nothing drops the outbox automatically: not a new build, not a 401.
- After the expense is in, its receipt is uploaded in the expense's change set (key `<key>-r`; on `change_set_not_appendable` on its own, key `<key>-r2`).

**Trying it.** `npm run build && npm run preview` serves the real build with its worker (the preview server proxies the API to the backend on :8080 like `npm run dev`). Without a backend: `npm run build:mock && npm run preview:mock` — a production build with the mocks inside the page (`dist-mock/`, never deployed; set `VITE_MOCK_TRIP_DAY` at build time), on http://127.0.0.1:5211. There, a request made while the browser says it is offline fails like a lost connection, and every API request is logged on `window.__tpMockLog` (method, path, `Idempotency-Key`). The mock data lives in memory: a reload starts the 示例之旅 again. In Chromium DevTools, Application → Service workers shows the worker; Network → Offline (also sets `navigator.onLine`). The mocks honour `Idempotency-Key` on POST expenses and attachments like the backend (`mocks/idempotency.ts`).

**Bundle.** The entry chunk is close to Vite's 500 kB warning: everything offline is lazy (`OfflineShell` and `NavStatus` are their own chunks; `boot.ts` too). The words only lazy chunks show are in `copy/offlineMore.ts`, deliberately outside `copy` (whatever `copy` holds is in the entry); so are the words of the pages that are always lazy — 历史 (`copy/history.ts`), 退税 (`copy/taxRefunds.ts`) and 连接 AI (`copy/ai.ts`) —, which their files import directly (`import { history as historyCopy } from '@/copy/history'`); the 退税 departure block and 回来后 load on their own, asked for as soon as their module loads.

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

1. **Route.** Add it to `src/app/routes.tsx` (every route of ui.md §1 is a real page now; anything else is 找不到这一页), loaded with the route's `lazy: lazy('x')` after adding the page to `src/app/pageModules.ts` (only 我的旅书 and 今天 are in the first chunk). Route `lazy` keeps the old page on screen while the new page's code loads (a thin bar shows after 150 ms); there is no full-page 正在加载 except on a first start with nothing cached. If the page is a tab's first screen, add its data to `app/prefetchData.ts` (see "Fast on a weak network"). A page that needs the wide two-column shell sets `handle: { layout: 'wide' }`. Build links with `routes.x()` from `src/app/paths.ts`, never by hand.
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
   - loading → `<Skeleton>` blocks inside `<LoadingRegion>`, shaped like the page (no spinners): draw the real `PageHeader` at once, then skeleton blocks of the loaded blocks' heights, so nothing moves when the data arrives. A block that would arrive after the rest and push the page either is waited for with the page (`firstLoad(q)` from `lib/firstLoad.ts`, which stops waiting after a failure) or opens with `<Reveal show>`. Images get a fixed box (`aspect-[3/2]` or a height) and fade in (`AuthImage`);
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

## 图册 (milestone 8)

`pages/album/` (route `/b/:bookId/album`, a bottom tab of its own between 账本 and 旅书, icon `PhotoIcon`; a tab root, so moving to it cross-fades; words in `copy/album.ts`, outside `copy`), `features/album/` (the upload queue and `AlbumEntry`), `api/album.ts` with hand-written `album.types.ts` (until `schema.gen.ts` is regenerated from 0.10.0). Besides the tab: each day (这一天的照片 N 张, under 这一天怎么走) and each item's detail (这里的照片 N 张, under 凭证; the album then has 返回 to the item), each with 传照片 (`?upload=1`), counted from `GET /album`. The tab's first screen (summary and the first 100 photos) is in `prefetchData.ts`.

- _Wall:_ ready photos 100 at a time (more load as the end scrolls near), by day with 未归类 last, or 按景点 (`?by=place`) in the day's item order. Tiles are the 400px `/thumb` as plain `<img loading="lazy">` (same-origin cookie; the server's `private, immutable` lets the browser keep them); a photo with `preview: pending` or `none` (RAW) shows its kind and file name. `?photo=<id>` opens the viewer: the 2048px `/preview` in a box of the registered `width`/`height` (only for the box), swiped with scroll snapping, who / when (book time zone) / where, 下载原图 (`<a download>` to `/original`), 存到手机 (fetch the original, then a second tap opens the share sheet with the file), 改归属, 删除 (mine only).
- _Upload_ (`features/album/uploadQueue.ts`, pure, `uploadQueue.test.ts`; `albumUploads.ts` wires it to the API, one queue per app so it goes on across pages, and asks before the page is closed while photos are on their way): per photo SHA-256 (native for ≤ 32 MB, else `lib/sha256.ts` in 4 MB slices) and, when the browser can decode it, a JPEG preview (`preview.ts`: `<img>` decode — upright —, canvas, long side ≤ 2048, ≤ 8 MiB); then register (with `item_id` or `date` from where it was opened, the decoded size for the box, `declared_mime`, `taken_at` from the file) → `PUT /content` (the file as picked, never re-encoded; XHR for progress) → `PUT /preview` when we have one → `complete`. Two at a time (the contract's parallel PUT limit); each photo is registered only when its turn comes, so at most two unfinished registrations are open at once (limit 50). No answer / 5xx: tries again after 2, 5, 15, 30, 60 s, then 重试; offline: waits for `online`; 429 (`album_busy`, `upload_in_progress`): waits `Retry-After`; `upload_reservation_limit`: waits for a slot, or says so; `checksum_mismatch`: sends again; a registration gone (404): registers again; `album_full` / too big / video / unknown format: stops with the reason (the refused registration is cancelled). The same bytes registered again: skipped (or resumed when unfinished). The queue's names, sizes and digests (never bytes) are kept in `localStorage` (`tp:album-uploads`, per member), so after a reload or offline it still shows what is left; picking the same file again goes on with its registration. My unfinished registrations from the server (`state=uploading`) not in the queue are listed under 上次没传完 with 放弃.
- _Pickers:_ `accept="image/*"` only. On iOS a list of exact types makes WebKit transcode a HEIC to the first listed type; the wildcard alone hands over the original (WebKit 267277, 292350, 303803). Check on a real phone that the stored SHA-256 matches the file in Photos. 拍照 (`capture`) gives whatever the camera writes for the web (JPEG on iPhone).
- _Download:_ a ZIP is a link with `download` clicked in the page (the session cookie goes with it), after a `HEAD` (which does not use up a ticket) so a refusal is said in words; checked photos first get a ticket (`POST /album/downloads`). In the home-screen app a big ZIP may not finish; the page says to use a computer or Safari for many photos, and 存到手机 for a few.
- _Offline:_ the summary and the ready photo lists are in the local cache allowlist (no place data, no file addresses), so the album and the counts open offline, with the thumbnails the browser kept. Never cached: originals, my unfinished and deleted lists.
- _Mocks:_ `handlers/album.ts`, `mocks/album.ts`, `fixtures/sampleAlbum.ts` (drawn pictures; a RAW without preview, one stuck at 生成中, one 未归类, one of mine deleted, one unfinished registration). Register / content (size and SHA-256 checked, content sniffed) / preview / complete, list filters and order, thumb / preview / original, move / delete / restore (atomic), tickets (single use, HEAD does not consume) and the ZIP (an empty one). Not mocked: upload activity (empty) and 设为配图. Tests use `features/album/testUtils.ts` (fetch instead of XHR).

## Mock API

`src/mocks/` covers the milestone-1 endpoints of `docs/contract/api.md`: `/me`, `/me/attention`, `/auth/dev-login`, `/auth/logout`, books (list, create, overview, patch, archive), members, invite, `/invites/{token}`, days, items (CRUD + move), legs (upsert, patch, delete), bookings (CRUD + claim / unclaim / mark-booked), changes (list, detail, revert, confirm, discard) and trash. Writes check the CSRF header and versions, return `X-Change-Set`, and can really be reverted.

Milestone 2 adds the ledger (`handlers/ledger.ts`, `ledger.ts`, `expenseRules.ts`, `fixtures/sampleLedger.ts`): expenses (CRUD, filters), balances, settlement, transfers (mark / confirm / take back), rates, budget, the tax-refund list, and `record_expense` on mark-booked. Someone else's personal expenses never come back, not even in 动态. In the 示例之旅, 1 JPY = 0.0485 CNY, one expense is in USD with no rate (not convertible), and one tax refund is ¥800 below the shop-day threshold.

Also mocked: `/me/attention` computed from the db (my bookings due within 7 days, transfers waiting for me, my AI's held changes, two-person requests waiting for my yes), the book settings endpoints (`handlers/settings.ts`: rename / leave / removal and deletion with their approvals, restore, `PUT /invite`), paged expenses (`cursor`, `limit`) and `expenses.csv` (`mocks/ledgerCsv.ts`). Day edits are change-set operations (`entity: "day"`, `entity_id: null`, `date`), and the trash restores by deletion id.

Milestone 4 adds attachments (`handlers/attachments.ts`, `attachments.ts`, `fixtures/sampleAttachments.ts`): upload (multipart, kept in memory), inbox, list by target, file, delete (trash, undoable), `/content` and `/thumb`, and `/photos` with a required source. Fixture files are generated few-pixel PNGs, a blank PDF, and drawn SVG pictures (`sampleCovers.ts` `placeSvg`, for the item detail). Someone else's inbox and someone else's personal receipts never come back, not by id, in 动态 or in the trash. In the 示例之旅, 阿树 has two pictures waiting, 小禾 one (invisible to 阿树), day 1 has a 配图, the 特急 has a PDF ticket, 入住河畔旅舍 has two 配图, an address, a link and a confirmation number, and 雾川博物馆 has a 配图, an address and a ticket screenshot on the item (what the item detail shows).

Milestone 5 adds the 旅书 (`handlers/bookReader.ts`, `handlers/bookPages.ts`, `publicBook.ts`, `exportBook.ts`, `fixtures/sampleBook.ts`): pages (CRUD, move, trash), journals (each person writes only their own), share settings and `GET /public/books/{token}`, built field by field from a whitelist (`publicBook.test.ts` plants confirmation numbers, a personal expense and attachment ids and checks none come out), and the Markdown / zip export. In the 示例之旅 the read-only link is on at `/s/sample-share-token`. `features/book/` holds the reading view shared by the in-app 旅书 and the public page, and the Markdown subset renderer (`Markdown`, never HTML).

After the merge of milestones 3–5: the link serves 配图 under its token (`/public/books/{token}/photos/{id}`, only those the payload shows; external ones only with `include.external_photos`, never a withheld stay's); the zip carries `attachments/` with what the viewer may see; the in-app 旅书 reads its pictures with the session (`ReaderImageContext` gives `ReaderFigure` an `AuthImage`). A day's 配图 is a `day` operation; compare and restore cover days' own fields and pages. Someone else's personal expense and its receipts stay out of the trash too, even after the expense is deleted. `mocks/crossPrivacy.test.ts` and `mocks/compareDaysPages.test.ts` hold these cross-feature cases; `app/crossLinks.test.tsx` the links between features.

OpenAPI 0.7.0 (backend B6): transfers follow the server's rights (`handlers/ledger.ts`: proxy mark / confirm / take back when the other person has no account or is gone, a one-step confirmation only by its marker — the mock keeps who marked each transfer in `db.transferMarks` —, and a payer who left may still take back their own 已转, 404 for anything else); unclaimed names are removed at once; the last claimed member leaving deletes the book, restorable only by them (`db.lastDeparture`); `/me/attention` has one `inbox_pending` per book with `count` and takes `book_id`; a refund that arrived without a rate keeps the card charge (`features/ledger/engine` `effectiveOf` / `fullyPriced`, same as the backend's `calc.Effective` / `FullyPriced`; the `frontend-parity` CI job checks it); `POST /snapshots` takes `final: true` (the mock keeps snapshots outside change sets, so it sends no `X-Change-Set` for it); comparisons carry `change_sets`; the CSV has a BOM, decimal amounts and `payers` / `participants`; an own 配图 may leave out its address and licence. Names are checked with `lib/names.ts`, which follows openapi `NameInput` exactly. Words only lazy pages show for these are in `copy/peopleMore.ts` and `copy/loginError.ts` (outside `copy`, like `copy/offlineMore.ts`).

Milestone 3 adds history and AI connections (`handlers/history.ts`, `handlers/ai.ts`, `compare.ts`, `history.ts`, `fixtures/sampleHistory.ts`): snapshots keep real content (the fixture's are rebuilt by undoing the change history after them), comparisons are computed by entity id with the change set behind each difference, and restoring one difference, a group or a whole version is a new change set that can be reverted. `Book.baseline` and `Day.drift` are computed against the 定稿. Confirming a held group checks each operation's version and reports the skipped ones. In the 示例之旅, the 定稿 is 2 days old and 6 differences behind (5 by 小禾's AI); 阿树 has two AI connections (Claude, which can write, and a read-only 灯塔笔记).
