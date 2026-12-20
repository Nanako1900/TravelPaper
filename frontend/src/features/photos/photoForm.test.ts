import { describe, expect, it } from 'vitest'
import { blankPhotoValues, photoSchema, toPhotoParts, valuesForOrigin, type PhotoFormValues } from './photoForm'

const errors = (v: PhotoFormValues, isPlace = false) => {
  const r = photoSchema(isPlace).safeParse(v)
  return r.success ? {} : Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]))
}

describe('photo form', () => {
  it('starts as my own picture, credited to me, all rights mine', () => {
    expect(blankPhotoValues('阿树')).toEqual({
      origin: 'own',
      sourceName: '阿树拍的',
      sourceUrl: '',
      author: '阿树',
      license: '保留所有权利',
    })
    expect(errors(blankPhotoValues('阿树'))).toEqual({})
  })

  it('cannot be saved without a source, an author or a licence', () => {
    expect(errors({ ...blankPhotoValues('阿树'), sourceName: '  ', author: '', license: ' ' })).toEqual({
      sourceName: '写上来源，没有来源不能保存',
      author: '写上作者',
      license: '写上许可，例如 CC BY 4.0',
    })
  })

  it('needs an https address for a picture from the web or an AI, but not for my own', () => {
    const web: PhotoFormValues = {
      origin: 'external',
      sourceName: '雾川观光协会',
      sourceUrl: '',
      author: '雾川观光协会',
      license: 'CC BY 4.0',
    }
    expect(errors(web)).toEqual({ sourceUrl: '这类图要写来源网址' })
    expect(errors({ ...web, origin: 'ai_generated' })).toEqual({ sourceUrl: '这类图要写来源网址' })
    expect(errors({ ...web, sourceUrl: 'http://example.org/a' })).toEqual({ sourceUrl: '网址要以 https:// 开头' })
    expect(errors({ ...web, sourceUrl: 'javascript:alert(1)' })).toEqual({ sourceUrl: '网址要以 https:// 开头' })
    expect(errors({ ...web, sourceUrl: 'https://example.org/a' })).toEqual({})
    expect(errors({ ...web, origin: 'own' })).toEqual({})
  })

  it('refuses an AI picture on a stay or sight', () => {
    const ai: PhotoFormValues = {
      origin: 'ai_generated',
      sourceName: '示例 AI',
      sourceUrl: 'https://example.org/ai',
      author: '阿树',
      license: 'CC0',
    }
    expect(errors(ai, true)).toEqual({ origin: 'AI 生成的图不能当作住处或景点的实景照片。' })
    expect(errors(ai, false)).toEqual({})
  })

  it('drops my own defaults when the picture is not mine, and brings them back', () => {
    const web = valuesForOrigin(blankPhotoValues('阿树'), 'external', '阿树')
    expect(web).toMatchObject({ origin: 'external', sourceName: '', author: '', license: '' })
    const typed = { ...web, license: 'CC BY 4.0' }
    expect(valuesForOrigin(typed, 'own', '阿树')).toMatchObject({
      origin: 'own',
      sourceName: '阿树拍的',
      author: '阿树',
      license: 'CC BY 4.0',
    })
  })

  it('sends the target and the credit as two objects, trimmed, without an empty address', () => {
    const parts = toPhotoParts(
      { origin: 'own', sourceName: ' 阿树拍的 ', sourceUrl: '', author: '阿树', license: ' 保留所有权利 ' },
      { type: 'day', id: '2027-01-01' },
    )
    expect(parts).toEqual({
      target: { type: 'day', id: '2027-01-01' },
      photo: { origin: 'own', source_name: '阿树拍的', author: '阿树', license: '保留所有权利' },
    })
    const web = toPhotoParts(
      {
        origin: 'external',
        sourceName: '雾川观光协会',
        sourceUrl: ' https://example.org ',
        author: '雾川观光协会',
        license: 'CC BY 4.0',
      },
      { type: 'item', id: 'i1' },
    )
    expect(web.photo.source_url).toBe('https://example.org')
  })
})
