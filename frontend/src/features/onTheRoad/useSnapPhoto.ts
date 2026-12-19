import type { Book } from '@/api/types'

/**
 * 拍一张 — THE HOOK FOR THE PHOTO INBOX (product design §8, milestone 4).
 *
 * Today there is no upload yet, so it opens the 记一笔 sheet with today's
 * date, like 记一笔. The inbox branch replaces the body of this hook: take a
 * photo or pick a file and POST /books/{id}/attachments without a target
 * (it lands in 待整理). The button and its place on every book page during
 * the trip stay as they are.
 */
export function useSnapPhoto(book: Book | undefined, fallback: () => void): () => void {
  void book
  return fallback
}
