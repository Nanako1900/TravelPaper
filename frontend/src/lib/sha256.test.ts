import { describe, expect, it } from 'vitest'
import { Sha256, sha256OfBlob } from './sha256'

const hex = (bytes: Uint8Array) => new Sha256().update(bytes).hex()
const node = async (bytes: Uint8Array<ArrayBuffer>) =>
  Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)), (b) => b.toString(16).padStart(2, '0')).join(
    '',
  )

describe('Sha256', () => {
  it('matches the FIPS 180-4 examples', () => {
    expect(hex(new Uint8Array())).toBe('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855')
    expect(hex(new TextEncoder().encode('abc'))).toBe(
      'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad',
    )
  })

  it('gives the same digest however the bytes are cut, at every padding edge', async () => {
    for (const n of [55, 56, 63, 64, 65, 119, 120, 1000]) {
      const bytes = Uint8Array.from({ length: n }, (_, i) => (i * 31 + 7) & 0xff)
      const h = new Sha256()
      for (let i = 0; i < n; i += 13) h.update(bytes.subarray(i, i + 13))
      expect(h.hex()).toBe(await node(bytes))
    }
  })

  it('hashes a blob in slices like the whole file', async () => {
    const bytes = Uint8Array.from({ length: 5 * 1024 * 1024 + 3 }, (_, i) => i & 0xff)
    expect(await sha256OfBlob(new Blob([bytes]))).toBe(await node(bytes))
  })
})
