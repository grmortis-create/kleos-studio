# Frontend brief - Kleos Studio UI

Read `docs/AGENT_BRIEF.md` first (rules for parallel work). Several agents build
pages at the same time. **Edit only the files you own.** Shared files are
read-only for you: `src/lib/*`, `src/components/ui/*`, `src/components/score.tsx`,
`src/components/charts/index.tsx`, `src/components/domain.tsx`,
`src/components/layout/*`, `src/App.tsx`, `src/main.tsx`, `src/styles.css`.
If you need a new reusable component, put it in your own folder
(`src/components/<your-area>/...`) or in your page file.

## Stack (versions are newer than you may remember)

- React 19, TypeScript 7 (`npx tsc --noEmit -p .` from `web/`), Vite 8.
- `react-router` v8: import from `'react-router'` (`Link`, `NavLink`, `useNavigate`,
  `useParams`, `useSearchParams`).
- TanStack Query v5 (`useQuery({ queryKey, queryFn })`, `useMutation`).
- Recharts 3 - but use the chart kit in `@/components/charts` first.
- `lucide-react` v1: **brand icons do not exist** (no `Youtube`, `Instagram`,
  `Twitter`, `Github`...). Use generic icons (`MonitorPlay`, `Camera`, `AtSign`...).
- `motion` (Framer Motion) from `'motion/react'`, `sonner` (`toast`), `cmdk`,
  `@dnd-kit/core` + `@dnd-kit/sortable`, `diff` (v9: `import { diffWords, diffLines } from 'diff'`),
  `date-fns`. **Do not run npm install.**
- Alias `@/` = `web/src/`.

## Building blocks (use them - consistency matters)

- `@/lib/api` - typed client for **every** endpoint (`api.creators()`, `api.generate()`...).
- `@/lib/types` - all data shapes (mirror of the Go model). Go nil slices arrive as
  `null`: always guard (`(x ?? [])`). Unset Go times are `"0001-01-01T00:00:00Z"`;
  the `ago()` / `date()` helpers show "–" for them.
- `@/lib/format` - `cn`, `compact`, `num`, `pct`, `score`, `usd`, `ago`, `date`,
  `duration`, `ms`, `bytes`, `bandOf`, `bandColor`, `BAND_LABEL`, `truncate`, `youtubeUrl`, `channelUrl`.
- `@/lib/meta` - `ELEMENTS` (label, color, icon per element), `VIDEO_ELEMENTS`,
  `ALL_ELEMENTS`, `PIPELINE` / `STATUS`, `PLATFORMS`, `SOCIAL_EDITOR_PLATFORMS`,
  `TASKS`, `providerColor(id)`.
- `@/lib/live` - jobs: endpoints that start background work return a `Job`.
  Call `trackJob(job, { success: 'msg', onDone: (j) => ... })` (adds it to the jobs
  panel and toasts the end). `useJob(id)` gives live progress (`progress` 0-1,
  `message`). `jobStore.wait(id)` returns a promise. Server events invalidate
  these query keys automatically - **use them**: `['creators']`, `['creator', id]`,
  `['creator-videos', id]`, `['creator-links', id]`, `['creator-history', id]`,
  `['creator-keywords', id]`, `['video', id]`, `['suggestions', ...]`, `['leads', ...]`,
  `['dashboard']`, `['providers']`, `['settings']`, `['arena', ...]`,
  `['clip-jobs', ...]`, `['discovery-run', id]`, `['activity', ...]`.
- `@/lib/hooks` - `useDebounced`, `useLocalState`, `useCopy`, `useHotkey`, `useTheme`.
- `@/components/ui` - `Button` (variants primary/brand/secondary/outline/ghost/subtle/danger),
  `IconButton`, `Card`, `CardHeader`, `CardBody`, `PageHeader`, `Section`, `Input`,
  `Textarea`, `Field`, `Select`, `Switch`, `Checkbox`, `Slider`, `Segmented`, `TagInput`,
  `Dialog`, `Sheet`, `Tooltip`, `Popover`, `Menu`, `Badge` (tones), `Spinner`, `Skeleton`,
  `EmptyState`, `ErrorState`, `Progress`, `Kbd`, `Avatar`, `CopyButton`, `CodeBlock`,
  `Tabs` (controlled underline tabs), `Stat`.
- `@/components/score` - `ScoreRing`, `ScorePill`, `BandBadge`, `ScoreBar`, `ElementLabel`,
  `ElementRow`, `Delta`, `CheckList`, `ElementScoreBlock`, `ElementStrip`.
- `@/components/charts` - `TrendChart`, `ElementRadar`, `DistributionChart`, `HBarChart`,
  `StackedColumns`, `ScatterPlot`, `Sparkline`, `Legend`, `TooltipCard`.
- `@/components/domain` - `CreatorIdentity`, `VideoThumb`, `YouTubePreview`
  (search / home / mobile / suggested), `AddCreatorDialog`, `AITargetPicker`,
  `useProviders`, `useDefaultTargets`, `ProviderIcon`, `Markdown`, `OfficialMark`, `truncateUrl`.

Look at `src/pages/Dashboard.tsx` as the reference page (structure, density, tone).

## Design rules

- Dark-first premium studio look (theme tokens; light theme works automatically).
  Use only token classes: `bg-bg`, `bg-surface`, `bg-surface-2`, `bg-surface-3`,
  `border-line`, `border-line-strong`, `text-fg`, `text-fg-2`, `text-fg-3`,
  `text-accent`, `bg-accent`, `bg-accent-soft`, `text-good-text`, `text-critical-text`,
  and CSS vars `var(--good|warning|serious|critical)`, `var(--s1..s8)`. No raw hex
  except platform brand colors from `PLATFORMS`.
- Layout: page = `PageHeader` + 12-column grids of `Card`s, `gap-4`/`gap-5`.
  Card titles in sentence case via `CardHeader`. Body text 13-14 px, labels 12-12.5 px.
- Every score 1-10 is shown with number + band color + (where space allows) label
  (`ScorePill`, `ScoreRing`, `BandBadge`) - never color alone.
- Data viz: element colors come from `ELEMENTS[el].color` (fixed order, never by rank);
  providers from `providerColor(id)`. A legend for >= 2 series; tooltips on every chart;
  thin marks; no dual axes; text never in series colors.
- States: skeletons while loading (no layout jump), `EmptyState` with the next action,
  `ErrorState` with retry, disabled buttons explain why (Tooltip).
- Interaction polish: hover states, keyboard access, `toast` for results, optimistic
  updates where safe, confirm destructive actions with a `Dialog`.
- Responsive: designed for 1280-1920 px, must still work at 1024 px.
- Copy: English UI, short, sentence case, concrete. Greek creator content shows as-is.

## Done means

- `npx tsc --noEmit -p .` passes (run it from `web/`; errors in files you do not
  own may appear while others work - ignore those, fix yours).
- No `any` leaks in props of exported components (internal `any` for Recharts payloads is fine).
- Final report: files you created, features, anything you could not finish, and any
  API gaps you found (endpoint/field you needed but does not exist).
