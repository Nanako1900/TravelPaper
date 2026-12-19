/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** `off` = talk to the real backend through the dev proxy instead of MSW. */
  readonly VITE_MOCK?: 'on' | 'off'
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
