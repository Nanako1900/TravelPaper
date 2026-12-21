import { describe, expect, it } from 'vitest'
import { copy } from '@/copy'
import type { UploadItem } from '@/features/album/uploadTypes'
import { uploadErrorText, uploadStatusText } from './uploadText'

const item = (patch: Partial<UploadItem>): UploadItem => ({
  key: 'k',
  bookId: 'b',
  owner: 'm',
  file: null,
  name: 'a.heic',
  size: 1000,
  destination: {},
  status: 'queued',
  loaded: 0,
  attempts: 0,
  ...patch,
})

describe('upload error words', () => {
  it('names the limits for a full album and a file too big, in decimal units like the server', () => {
    expect(uploadErrorText({ code: 'album_full', used: 19_500_000_000, limit: 20_000_000_000 })).toBe(
      '图册满了（已用 19.5 GB，上限 20 GB），删掉一些再传。',
    )
    expect(uploadErrorText({ code: 'payload_too_large', size: 150_000_000, limit: 100_000_000 })).toBe(
      '这张有 150 MB，超过了单张 100 MB 的上限。',
    )
    expect(uploadErrorText({ code: 'album_full' })).toBe('图册满了，删掉一些再传。')
  })

  it('has its own sentence for each album code, and the shared ones for the rest', () => {
    for (const code of ['video_not_supported', 'unsupported_album_file', 'checksum_mismatch'] as const)
      expect(uploadErrorText({ code })).toMatch(/[\u4e00-\u9fff]/)
    expect(uploadErrorText({ code: 'upload_reservation_limit' })).toContain('上次没传完')
    expect(uploadErrorText({ code: 'unauthenticated' })).toBe(copy.errors.unauthenticated)
    expect(uploadErrorText({ code: 'album_busy' })).toBe(copy.errors.album_busy)
  })
})

describe('upload status line', () => {
  it('shows progress, waits with seconds left, and skipped duplicates', () => {
    expect(uploadStatusText(item({ status: 'uploading', loaded: 420 }), 0)).toBe('正在上传 42%')
    expect(uploadStatusText(item({ status: 'waiting', wait: { reason: 'busy', until: 7000 } }), 1000)).toBe(
      '服务器忙，6 秒后再试',
    )
    expect(uploadStatusText(item({ status: 'waiting', wait: { reason: 'network', until: 2500 } }), 1000)).toBe(
      '没连上，2 秒后再试',
    )
    expect(uploadStatusText(item({ status: 'waiting', wait: { reason: 'offline', until: null } }), 0)).toBe(
      '没有网络，连上后自动接着传',
    )
    expect(uploadStatusText(item({ status: 'skipped', wasDeleted: true }), 0)).toContain('你删过')
    expect(uploadStatusText(item({ status: 'failed', error: { code: 'video_not_supported' } }), 0)).toBe(
      '图册暂时不收视频。',
    )
  })
})
