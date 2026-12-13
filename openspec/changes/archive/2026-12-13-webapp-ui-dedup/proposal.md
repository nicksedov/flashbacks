# Proposal

## Why

A frontend review of `webapp/src` found the same UI behaviour implemented several
times: four gallery/trash grids hand-roll the same section-header and responsive
grid markup (one breakpoint class string appears seven times), each collection
screen repeats its own skeleton/error/empty/pagination scaffolding, destructive
delete confirmations exist in three different shapes, the selection-action
registration effect is copy-pasted between Gallery and Smart Search, and
`api/client.ts` carries five near-identical request wrappers. Alongside the
duplication, three modules are dead weight: `components/settings/ProviderConfigForm.tsx`
(212 lines, superseded by inline code in the LLM providers tab),
`api/deepseek.ts` (264 lines, zero importers) and three unused toast helpers.
Every duplicate is a place where a fix or a design-system change has to be
applied N times, which is how the drift below `docs/design-system.md` keeps
growing.

## What Changes

- Introduce one shared composition primitive for collection screens (initial
  skeleton, error banner, empty state, scroll sentinel, pagination footer) and
  use it in the gallery, calendar, geolocation, folders, EXIF, OCR and trash
  views.
- Introduce one shared section-grid primitive for grouped image collections
  (folder-grouped gallery, EXIF groups, calendar date groups, trash date groups)
  with a single source for the responsive column token and the section header.
- Collapse the destructive-confirmation variants onto the shared dialog
  primitives: single-file delete uses `DeleteConfirmDialog`, permanent delete
  uses `ConfirmDialog`, and bulk delete uses one modal (the current
  `BulkDeleteDialog`/`DeleteFilesModal` pair becomes one component).
- Extract the selection-action registration (`registerActions` effect and the
  stable-callback ref) into one hook shared by the Gallery "All images" view and
  Smart Search.
- Collapse `api/client.ts` to one request helper parameterised by method, and
  reuse the shared URL/download helpers instead of rebuilding `/api/image` URLs.
- Reuse `useIntersectionObserver` in the view-level sentinels instead of four
  ad-hoc `new IntersectionObserver` blocks, and reuse `EmptyState` for the
  remaining inline empty blocks (Smart Search, OCR tab).
- Remove dead code: `components/settings/ProviderConfigForm.tsx`,
  `api/deepseek.ts`, `showToastInfo`/`showToastWarning`/`showToastResult`, the
  one-line `components/auth/AdminPanel.tsx` re-export shim, and the duplicated
  local `GeoBounds` interface.
- Rename the two `providers/` context modules so they no longer differ only by
  letter case, and rename `ExifFoldersView` to a name matching what it renders.

No user-visible behaviour change is intended: the same dialogs, empty states,
grid geometry and delete flows must render as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `design-system`: add requirements that collection screens compose their
  loading/error/empty/scroll states, grouped image sections and destructive
  confirmations through single shared primitives, so the existing "unified empty
  state", "unified loading state" and "destructive action confirmation"
  requirements are enforced at composition level rather than per screen.

## Non-goals

- No visual redesign: grid breakpoints, spacing, dialog copy and i18n strings
  stay as they are (all touched strings already exist in `en` and `ru`).
- No API, OpenAPI/MCP contract, Go or database change; no `make generate-types`
  run since `docs/api-contracts/core.yaml` is untouched.
- Migrating the hand-written DTOs in `webapp/src/types/index.ts` onto the
  generated `components["schemas"]` of `webapp/src/types/api.ts` is a separate
  change; the generated file stays as the OpenAPI-derived contract artifact.
- Splitting `components/gallery/UnifiedLightbox.tsx` (1051 lines) into per-mode
  containers is a separate change; this change only removes duplication around
  it.
- No new dependency, no change to `package.json` runtime dependencies.

## Impact

- Webapp only: `webapp/src/components/**` (gallery, trash, tabs),
  `webapp/src/hooks/**`, `webapp/src/api/client.ts`, `webapp/src/lib/**`,
  `webapp/src/providers/**`, plus unit tests.
- Deleted modules: `webapp/src/components/settings/ProviderConfigForm.tsx`,
  `webapp/src/api/deepseek.ts`.
- No changes to `docs/api-contracts/*.yaml`, backend services, `tests/e2e`
  selectors or `webapp/public/*` (PWA assets untouched).
- Required checks on this branch: `cd webapp && npm run lint && npx tsc -b && npm
  test`, plus `npm run build` because shared components change the bundle.
