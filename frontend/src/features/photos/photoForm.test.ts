import { describe, expect, it } from 'vitest'
import { blankPhotoValues, photoSchema, toPhotoFields, type PhotoFormValues } from './photoForm'

const errors = (v: PhotoFormValues, isPlace = false) => {
  const r = photoSchema(isPlace).safeParse(v)
  return r.success ? {} : Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]))
}

describe('photo form', () => {
  it('starts as my own picture, credited to me', () => {
    expect(blankPhotoValues('阿树')).toMatchObject({ origin: 'own', sourceName: '阿树拍的' })
  })

  it('cannot be saved without a source', () => {
    expect(errors({ ...blankPhotoValues('阿树'), sourceName: '  ' })).toEqual({
      sourceName: '写上来源，没有来源不能保存',
    })
  })

  it('needs a web address for a picture from the web, and only http(s)', () => {
    const web = { ...blankPhotoValues('阿树'), origin: 'external' as const, sourceName: '雾川观光协会' }
    expect(errors(web)).toEqual({ sourceUrl: '网上的照片要写来源网址' })
    expect(errors({ ...web, sourceUrl: 'javascript:alert(1)' })).toEqual({
      sourceUrl: '网址要以 http:// 或 https:// 开头',
    })
    expect(errors({ ...web, sourceUrl: 'https://example.org/a' })).toEqual({})
  })

  it('refuses an AI picture on a stay or sight', () => {
    const ai = { ...blankPhotoValues('阿树'), origin: 'ai_generated' as const, sourceName: '我的 AI' }
    expect(errors(ai, true)).toEqual({ origin: 'AI 生成的图不能当作住处或景点的实景照片。' })
    expect(errors(ai, false)).toEqual({})
  })

  it('sends trimmed fields and leaves out empty optional ones', () => {
    const fields = toPhotoFields(
      {
        origin: 'external',
        sourceName: ' 雾川观光协会 ',
        sourceUrl: 'https://example.org',
        author: '',
        license: ' CC BY 4.0 ',
      },
      { type: 'day', id: '2027-01-01' },
    )
    expect(fields).toEqual({
      target_type: 'day',
      target_id: '2027-01-01',
      origin: 'external',
      source_name: '雾川观光协会',
      source_url: 'https://example.org',
      author: undefined,
      license: 'CC BY 4.0',
    })
  })
})
