import { describe, expect, it } from 'vitest'
import { blankPhotoValues, photoSchema, toPhotoParts, type PhotoFormValues } from './photoForm'

const errors = (v: PhotoFormValues, isPlace = false) => {
  const r = photoSchema(isPlace).safeParse(v)
  return r.success ? {} : Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]))
}

describe('photo form', () => {
  it('starts as our own picture, which asks for nothing more', () => {
    expect(blankPhotoValues()).toEqual({ origin: 'own', sourceName: '', sourceUrl: '' })
    expect(errors(blankPhotoValues())).toEqual({})
  })

  it('needs a source and its https address for a picture from elsewhere or an AI', () => {
    const web: PhotoFormValues = { origin: 'external', sourceName: '', sourceUrl: '' }
    expect(errors(web)).toEqual({ sourceName: '写上来源，没有来源不能保存', sourceUrl: '这类图要写来源网址' })
    const named = { ...web, sourceName: '雾川观光协会' }
    expect(errors({ ...named, origin: 'ai_generated' })).toEqual({ sourceUrl: '这类图要写来源网址' })
    expect(errors({ ...named, sourceUrl: 'http://example.org/a' })).toEqual({ sourceUrl: '网址要以 https:// 开头' })
    expect(errors({ ...named, sourceUrl: 'javascript:alert(1)' })).toEqual({ sourceUrl: '网址要以 https:// 开头' })
    expect(errors({ ...named, sourceUrl: 'https://example.org/a' })).toEqual({})
    expect(errors({ ...web, origin: 'own' })).toEqual({})
  })

  it('refuses an AI picture on a stay or sight', () => {
    const ai: PhotoFormValues = { origin: 'ai_generated', sourceName: '示例 AI', sourceUrl: 'https://example.org/ai' }
    expect(errors(ai, true)).toEqual({ origin: 'AI 生成的图不能当作住处或景点的实景照片。' })
    expect(errors(ai, false)).toEqual({})
  })

  it('sends only the origin for our own picture, and the source trimmed for others', () => {
    const own = toPhotoParts(
      { origin: 'own', sourceName: '留下的字', sourceUrl: 'https://example.org' },
      { type: 'day', id: '2027-01-01' },
    )
    expect(own).toEqual({ target: { type: 'day', id: '2027-01-01' }, photo: { origin: 'own' } })
    const web = toPhotoParts(
      { origin: 'external', sourceName: ' 雾川观光协会 ', sourceUrl: ' https://example.org ' },
      { type: 'item', id: 'i1' },
    )
    expect(web.photo).toEqual({ origin: 'external', source_name: '雾川观光协会', source_url: 'https://example.org' })
  })
})
