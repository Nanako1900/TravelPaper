import { createContext, type ReactNode } from 'react'

/**
 * How the reader draws a picture. The public page uses plain addresses under
 * its token; the in-app 旅书 provides a renderer that reads attachments with
 * the session (no guessable public address, architecture.md §7).
 */
export const ReaderImageContext = createContext<((url: string, alt: string) => ReactNode) | null>(null)
