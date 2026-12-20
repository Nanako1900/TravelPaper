import { describe, expect, it } from 'vitest'
import { checkFile, MAX_FILE_BYTES } from './fileChecks'

const file = (name: string, type: string, size = 10) => {
  const f = new File(['x'], name, { type })
  Object.defineProperty(f, 'size', { value: size })
  return f
}

describe('checkFile', () => {
  it('accepts photos and PDFs up to 20 MB', () => {
    expect(checkFile(file('a.jpg', 'image/jpeg'))).toBeNull()
    expect(checkFile(file('b.pdf', 'application/pdf', MAX_FILE_BYTES))).toBeNull()
  })

  it('says plainly why a file cannot go up', () => {
    expect(checkFile(file('c.docx', 'application/msword'))).toBe('c.docx 不是图片或 PDF，传不了。')
    expect(checkFile(file('d.svg', 'image/svg+xml'))).toBe('d.svg 不是图片或 PDF，传不了。')
    expect(checkFile(file('h.heic', 'image/heic'))).toBe('h.heic 不是图片或 PDF，传不了。')
    expect(checkFile(file('e.png', 'image/png', MAX_FILE_BYTES + 1))).toBe('e.png 超过 20 MB，传不了。')
    expect(checkFile(file('f.png', 'image/png', 0))).toBe('f.png 是空文件。')
  })

  it('refuses a PDF where only a picture will do', () => {
    expect(checkFile(file('g.pdf', 'application/pdf'), true)).toBe('g.pdf 不是图片或 PDF，传不了。')
  })
})
