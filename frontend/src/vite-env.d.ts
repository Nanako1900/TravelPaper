/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** `off` = talk to the real backend through the dev proxy instead of MSW. */
  readonly VITE_MOCK?: 'on' | 'off'
  /** Dev only: the mock scenario, over the stored one (README "Mock API"). */
  readonly VITE_MOCK_SCENARIO?: string
  /** Dev only: pin the day of the trip, over the stored one, e.g. `1 16:00`. */
  readonly VITE_MOCK_TRIP_DAY?: string
  /** Dev only: give the sample book a drawn cover (`bright`, `dark`, `busy`), over the stored one. */
  readonly VITE_MOCK_COVER?: string
}

/**
 * Set at build time (vite.config.ts): a hash of the API types. A copy of the
 * local cache written with other types is dropped; a new build with the same
 * types keeps it (README "Offline").
 */
declare const __CACHE_FORMAT__: string

interface ImportMeta {
  readonly env: ImportMetaEnv
}
