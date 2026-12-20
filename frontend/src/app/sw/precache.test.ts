import { describe, expect, it } from 'vitest'
import { precacheList, shellVersion, shortHash } from './precache'

describe('precache list (made at build time)', () => {
  it('keeps the page, every code and style chunk, icons and the manifest, sorted, with absolute paths', () => {
    const list = precacheList(
      ['index.html', 'assets/index-abc.js', 'assets/LedgerPage-x1.js', 'assets/index-abc.css'],
      ['manifest.json', 'favicon.svg', 'icons/icon-192.png'],
    )
    expect(list).toEqual([
      '/assets/LedgerPage-x1.js',
      '/assets/index-abc.css',
      '/assets/index-abc.js',
      '/favicon.svg',
      '/icons/icon-192.png',
      '/index.html',
      '/manifest.json',
    ])
  })

  it('never lists the worker itself, MSW, source maps, dotfiles or unknown kinds of file', () => {
    const list = precacheList(
      ['sw.js', 'assets/index-abc.js.map', 'assets/a.txt', 'mockServiceWorker.js'],
      ['.DS_Store', 'mockServiceWorker.js', 'icons/.hidden.png'],
    )
    expect(list).toEqual([])
  })

  it('lists a file once even when Vite and public/ both have it', () => {
    expect(precacheList(['favicon.svg'], ['favicon.svg', '/favicon.svg'])).toEqual(['/favicon.svg'])
  })

  it('gives a new version whenever a file name or an unhashed file changes, the same otherwise', () => {
    const a = shellVersion(['/assets/a-1.js', '/index.html'], ['<html>1'])
    expect(shellVersion(['/assets/a-1.js', '/index.html'], ['<html>1'])).toBe(a)
    expect(shellVersion(['/assets/a-2.js', '/index.html'], ['<html>1'])).not.toBe(a)
    expect(shellVersion(['/assets/a-1.js', '/index.html'], ['<html>2'])).not.toBe(a)
    expect(shortHash('x')).toMatch(/^[0-9a-f]{8}$/)
  })
})
