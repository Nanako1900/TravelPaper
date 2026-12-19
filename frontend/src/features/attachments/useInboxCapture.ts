import { useUploads } from './useUploads'

/**
 * For the fixed 拍一张 button of the 路上 phase (product design §6.1, §8.1):
 * `capture(files)` takes a file selection (an `<input type="file">`'s
 * `files`, or an array) and uploads it into my 待整理 — checked for type and
 * size first, one at a time, with progress, retry and an 撤回 toast. Render
 * `<UploadList uploads={capture.uploads} />` near the button to show progress
 * and failures. The host must stay mounted while uploads run.
 */
export function useInboxCapture(bookId: string) {
  const uploads = useUploads(bookId)
  return { capture: uploads.add, uploads }
}
