/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** `off` = talk to the real backend through the dev proxy instead of MSW. */
  readonly VITE_MOCK?: 'on' | 'off'
}

/** Set at build time (vite.config.ts): a copy of the local cache from another build is dropped. */
declare const __APP_BUILD__: string

interface ImportMeta {
  readonly env: ImportMetaEnv
}
