import { describe, expect, it } from 'vitest'
import { dictionaries } from './i18n'
import { ago, num, parsePorts } from './format'
import { qs } from './api'

describe('i18n', () => {
  it('uz and en have identical keys and no empty values', () => {
    const uz = Object.keys(dictionaries.uz).sort()
    const en = Object.keys(dictionaries.en).sort()
    expect(en).toEqual(uz)
    for (const d of [dictionaries.uz, dictionaries.en]) for (const v of Object.values(d)) expect(v.trim()).not.toBe('')
  })
})

describe('format', () => {
  it('parsePorts keeps only valid ports', () => {
    expect(parsePorts('25, 587 x 70000 0 443')).toEqual([25, 587, 443])
  })
  it('num handles nulls', () => {
    expect(num(null)).toBe('—')
    expect(num(12.345, 1, '%')).toBe('12.3%')
  })
  it('ago formats relative time', () => {
    const now = Date.parse('2026-01-01T00:10:00Z')
    expect(ago('2026-01-01T00:09:30Z', now)).toBe('30 s oldin')
    expect(ago('2026-01-01T00:00:00Z', now)).toBe('10 daq oldin')
  })
})

describe('qs', () => {
  it('skips empty values', () => {
    expect(qs({ a: 1, b: '', c: undefined, d: 'x y' })).toBe('?a=1&d=x+y')
  })
})
