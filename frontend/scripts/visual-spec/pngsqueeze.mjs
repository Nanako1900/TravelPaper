/**
 * Lossless PNG recompression without extra tools: decode the 8-bit RGB(A)
 * pictures the browser writes, pick a filter per row (the smallest sum of
 * absolute differences, as libpng does), drop the alpha channel when every
 * pixel is opaque, and deflate at level 9. The pixels stay exactly the same.
 * Used when neither oxipng nor pngquant is installed.
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { deflateSync, inflateSync, constants } from 'node:zlib'

const SIG = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])

const CRC = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})
function crc32(buf) {
  let c = 0xffffffff
  for (const b of buf) c = CRC[(c ^ b) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}
function chunk(type, data) {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length)
  const td = Buffer.concat([Buffer.from(type, 'latin1'), data])
  const c = Buffer.alloc(4)
  c.writeUInt32BE(crc32(td))
  return Buffer.concat([len, td, c])
}

function paeth(a, b, c) {
  const p = a + b - c
  const pa = Math.abs(p - a)
  const pb = Math.abs(p - b)
  const pc = Math.abs(p - c)
  return pa <= pb && pa <= pc ? a : pb <= pc ? b : c
}

function unfilter(raw, width, height, bpp) {
  const stride = width * bpp
  const out = Buffer.alloc(stride * height)
  let pos = 0
  for (let y = 0; y < height; y++) {
    const type = raw[pos++]
    const row = y * stride
    const prev = row - stride
    for (let x = 0; x < stride; x++) {
      const v = raw[pos++]
      const a = x >= bpp ? out[row + x - bpp] : 0
      const b = y > 0 ? out[prev + x] : 0
      const c = x >= bpp && y > 0 ? out[prev + x - bpp] : 0
      let r
      if (type === 0) r = v
      else if (type === 1) r = v + a
      else if (type === 2) r = v + b
      else if (type === 3) r = v + ((a + b) >> 1)
      else r = v + paeth(a, b, c)
      out[row + x] = r & 0xff
    }
  }
  return out
}

function filter(pix, width, height, bpp) {
  const stride = width * bpp
  const out = Buffer.alloc((stride + 1) * height)
  const cand = Array.from({ length: 5 }, () => Buffer.alloc(stride))
  for (let y = 0; y < height; y++) {
    const row = y * stride
    const prev = row - stride
    let best = 0
    let bestSum = Infinity
    for (let t = 0; t < 5; t++) {
      const buf = cand[t]
      let sum = 0
      for (let x = 0; x < stride; x++) {
        const v = pix[row + x]
        const a = x >= bpp ? pix[row + x - bpp] : 0
        const b = y > 0 ? pix[prev + x] : 0
        const c = x >= bpp && y > 0 ? pix[prev + x - bpp] : 0
        let f
        if (t === 0) f = v
        else if (t === 1) f = v - a
        else if (t === 2) f = v - b
        else if (t === 3) f = v - ((a + b) >> 1)
        else f = v - paeth(a, b, c)
        f &= 0xff
        buf[x] = f
        sum += f < 128 ? f : 256 - f
        if (sum >= bestSum) break
      }
      if (sum < bestSum) {
        bestSum = sum
        best = t
      }
    }
    // recompute the chosen row in full (the loop may have stopped early)
    const o = y * (stride + 1)
    out[o] = best
    for (let x = 0; x < stride; x++) {
      const v = pix[row + x]
      const a = x >= bpp ? pix[row + x - bpp] : 0
      const b = y > 0 ? pix[prev + x] : 0
      const c = x >= bpp && y > 0 ? pix[prev + x - bpp] : 0
      let f
      if (best === 0) f = v
      else if (best === 1) f = v - a
      else if (best === 2) f = v - b
      else if (best === 3) f = v - ((a + b) >> 1)
      else f = v - paeth(a, b, c)
      out[o + 1 + x] = f & 0xff
    }
  }
  return out
}

/** Rewrites `path` in place when the result is smaller. Returns [before, after] bytes. */
export function squeezePng(path) {
  const buf = readFileSync(path)
  if (!buf.subarray(0, 8).equals(SIG)) return [buf.length, buf.length]
  let pos = 8
  let ihdr = null
  const idat = []
  while (pos < buf.length) {
    const len = buf.readUInt32BE(pos)
    const type = buf.toString('latin1', pos + 4, pos + 8)
    const data = buf.subarray(pos + 8, pos + 8 + len)
    if (type === 'IHDR') ihdr = data
    else if (type === 'IDAT') idat.push(data)
    pos += 12 + len
  }
  if (!ihdr) return [buf.length, buf.length]
  const width = ihdr.readUInt32BE(0)
  const height = ihdr.readUInt32BE(4)
  const depth = ihdr[8]
  const colorType = ihdr[9]
  const interlace = ihdr[12]
  if (depth !== 8 || interlace !== 0 || (colorType !== 6 && colorType !== 2)) return [buf.length, buf.length]
  const bpp = colorType === 6 ? 4 : 3
  let pix = unfilter(inflateSync(Buffer.concat(idat)), width, height, bpp)
  let outType = colorType
  let outBpp = bpp
  if (bpp === 4) {
    let opaque = true
    for (let i = 3; i < pix.length; i += 4)
      if (pix[i] !== 255) {
        opaque = false
        break
      }
    if (opaque) {
      const rgb = Buffer.alloc(width * height * 3)
      for (let i = 0, j = 0; i < pix.length; i += 4, j += 3) {
        rgb[j] = pix[i]
        rgb[j + 1] = pix[i + 1]
        rgb[j + 2] = pix[i + 2]
      }
      pix = rgb
      outType = 2
      outBpp = 3
    }
  }
  const data = deflateSync(filter(pix, width, height, outBpp), {
    level: 9,
    memLevel: 9,
    strategy: constants.Z_DEFAULT_STRATEGY,
  })
  const head = Buffer.from(ihdr)
  head[9] = outType
  const out = Buffer.concat([SIG, chunk('IHDR', head), chunk('IDAT', data), chunk('IEND', Buffer.alloc(0))])
  if (out.length < buf.length) writeFileSync(path, out)
  return [buf.length, Math.min(out.length, buf.length)]
}
