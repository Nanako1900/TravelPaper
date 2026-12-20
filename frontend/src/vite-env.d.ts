/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** `off` = talk to the real backend through the dev proxy instead of MSW. */
  readonly VITE_MOCK?: 'on' | 'off'
  /** Dev only: the mock scenario, over the stored one (README "Mock API"). */
  readonly VITE_MOCK_SCENARIO?: string
  /** Dev only: pin the day of the trip, over the stored one, e.g. `1 16:00`. */
  readonly VITE_MOCK_TRIP_DAY?: string
}

/** Set at build time (vite.config.ts): a copy of the local cache from another build is dropped. */
declare const __APP_BUILD__: string

interface ImportMeta {
  readonly env: ImportMetaEnv
}
