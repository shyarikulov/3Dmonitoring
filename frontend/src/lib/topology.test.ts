import { describe, expect, it } from 'vitest'
import { mergeEdges, radialLayout } from './topology'

describe('mergeEdges', () => {
  it('keeps uplinks that have no network point', () => {
    const e = mergeEdges({
      edges: [],
      links: [{ source: 1, target: 2, port: 'Gi1/0/1', kind: 'lldp', confidence: 'high', medium: 'ethernet', last_seen: '' }],
    })
    expect(e).toHaveLength(1)
    expect(e[0]).toMatchObject({ source: 1, target: 2, kind: 'lldp', point: null })
  })

  it('draws a pair known from both sources once and keeps both attributes', () => {
    const e = mergeEdges({
      edges: [{ source: 1, target: 3, port: 'Gi1/0/5', point: 'A-12', vlan: 20, link: 'up' }],
      links: [
        { source: 1, target: 3, port: '5', kind: 'fdb', confidence: 'medium', medium: 'ethernet', last_seen: '' },
        { source: 1, target: 4, port: '6', kind: 'fdb', confidence: 'medium', medium: 'ethernet', last_seen: '' },
      ],
    })
    expect(e).toHaveLength(2)
    const both = e.find((x) => x.target === 3)!
    expect(both).toMatchObject({ point: 'A-12', vlan: 20, link: 'up', kind: 'fdb', port: 'Gi1/0/5' })
  })

  it('works with an older API response without links', () => {
    expect(mergeEdges({ edges: [{ source: 1, target: 2, port: null, point: 'P1', vlan: null, link: null }] })).toHaveLength(1)
  })
})

describe('radialLayout', () => {
  it('places every node, core in the centre and devices further out than their switch', () => {
    // core 1 → dist 2,3 → cameras 10..19 under 2, 20..29 under 3, plus isolated 99
    const edges = [{ source: 1, target: 2 }, { source: 1, target: 3 }]
    for (let i = 10; i < 20; i++) edges.push({ source: 2, target: i })
    for (let i = 20; i < 30; i++) edges.push({ source: 3, target: i })
    const ids = [1, 2, 3, ...Array.from({ length: 20 }, (_, i) => 10 + i), 99]
    const p = radialLayout(ids, edges)
    expect(p.size).toBe(ids.length)
    const r = (id: number) => Math.hypot(p.get(id)!.x, p.get(id)!.y)
    expect(r(2)).toBeGreaterThan(r(1))
    expect(r(15)).toBeGreaterThan(r(2))
    for (const v of p.values()) expect(Number.isFinite(v.x) && Number.isFinite(v.y)).toBe(true)
  })

  it('survives cycles and unknown endpoints', () => {
    const p = radialLayout([1, 2, 3], [{ source: 1, target: 2 }, { source: 2, target: 3 }, { source: 3, target: 1 }, { source: 7, target: 1 }])
    expect(p.size).toBe(3)
  })

  it('a single root sits in the centre', () => {
    const p = radialLayout([1, 2], [{ source: 1, target: 2 }])
    expect(p.get(1)).toEqual({ x: 0, y: 0 })
  })
})

describe('view export helpers', async () => {
  const { slug, dataUrlToBlob } = await import('@/scene/ViewTools')
  it('makes safe file names from Uzbek building/floor names', () => {
    expect(slug('SIMULYATSIYA: qandolat zavodi-1-qavat: ishlab chiqarish (sim)')).toBe('simulyatsiya-qandolat-zavodi-1-qavat-ishlab-chiqarish-sim')
    expect(slug('  ')).toBe('infra3d')
    expect(slug('a/../../etc')).toBe('a-etc')
  })
  it('decodes a PNG data URL into bytes without fetch', async () => {
    const b = dataUrlToBlob('data:image/png;base64,iVBORw0KGgo=')
    expect(b.type).toBe('image/png')
    const bytes = new Uint8Array(await b.arrayBuffer())
    expect(Array.from(bytes.slice(0, 4))).toEqual([0x89, 0x50, 0x4e, 0x47])
  })
})
