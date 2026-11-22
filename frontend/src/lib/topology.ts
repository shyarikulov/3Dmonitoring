import type { Status } from './types'

export type LinkKind = 'manual' | 'lldp' | 'fdb'

export interface Topo {
  nodes: { id: number; name: string; type: string; status: Status; ip: string | null; sim: boolean }[]
  edges: { source: number; target: number; port: string | null; point: string; vlan: number | null; link: string | null }[]
  links?: { source: number; target: number; port: string | null; kind: LinkKind; confidence: string; medium: string; last_seen: string }[]
  note: string
}

/** One drawn line: a network point record, a device uplink, or both for the same switch→device pair. */
export interface TopoEdge {
  source: number
  target: number
  port: string | null
  point: string | null
  vlan: number | null
  link: string | null
  kind: LinkKind | null
  confidence: string | null
}

export const kindLabel: Record<LinkKind, string> = { manual: 'qo‘lda', lldp: 'LLDP', fdb: 'MAC jadvali' }

/** Merges network-point edges and uplink records; a pair present in both is drawn once. */
export function mergeEdges(data: Pick<Topo, 'edges' | 'links'>): TopoEdge[] {
  const out = new Map<string, TopoEdge>()
  for (const l of data.links ?? []) {
    out.set(`${l.source}-${l.target}`, {
      source: l.source,
      target: l.target,
      port: l.port,
      point: null,
      vlan: null,
      link: null,
      kind: l.kind,
      confidence: l.confidence,
    })
  }
  for (const e of data.edges) {
    const key = `${e.source}-${e.target}`
    const prev = out.get(key)
    out.set(key, {
      source: e.source,
      target: e.target,
      port: e.port ?? prev?.port ?? null,
      point: e.point,
      vlan: e.vlan,
      link: e.link,
      kind: prev?.kind ?? null,
      confidence: prev?.confidence ?? null,
    })
  }
  return [...out.values()]
}

/**
 * Radial tree layout for large graphs (force layout is O(n²) per step and freezes
 * the browser at ~1500 nodes). Edges point switch → attached device; each node
 * gets an angular sector proportional to the number of leaves below it and a
 * radius by depth, so core sits in the middle and end devices on the rim.
 * Nodes without an upstream (roots, isolated ones) hang off a virtual centre.
 */
export function radialLayout(ids: number[], edges: { source: number; target: number }[], ring = 260): Map<number, { x: number; y: number }> {
  const known = new Set(ids)
  const children = new Map<number, number[]>()
  const parent = new Map<number, number>()
  for (const e of edges) {
    if (!known.has(e.source) || !known.has(e.target) || e.source === e.target || parent.has(e.target)) continue
    parent.set(e.target, e.source)
    const c = children.get(e.source)
    if (c) c.push(e.target)
    else children.set(e.source, [e.target])
  }
  // walk from roots; anything left unvisited sits on a cycle and becomes a root itself
  const order: number[] = []
  const seen = new Set<number>()
  const walk = (root: number) => {
    const stack = [root]
    while (stack.length) {
      const n = stack.pop()!
      if (seen.has(n)) continue
      seen.add(n)
      order.push(n)
      for (const c of children.get(n) ?? []) if (!seen.has(c)) stack.push(c)
    }
  }
  const roots = ids.filter((id) => !parent.has(id))
  roots.forEach(walk)
  for (const id of ids) {
    if (!seen.has(id)) {
      roots.push(id)
      walk(id)
    }
  }
  // tree children only (edges into already-visited nodes are ignored for layout)
  const tree = new Map<number, number[]>()
  const depth = new Map<number, number>()
  roots.forEach((r) => depth.set(r, 1))
  for (const n of order) {
    for (const c of children.get(n) ?? []) {
      if (depth.has(c)) continue
      depth.set(c, depth.get(n)! + 1)
      const t = tree.get(n)
      if (t) t.push(c)
      else tree.set(n, [c])
    }
  }
  const leaves = new Map<number, number>()
  for (let i = order.length - 1; i >= 0; i--) {
    const n = order[i]
    const kids = tree.get(n)
    leaves.set(n, kids ? kids.reduce((s, c) => s + (leaves.get(c) ?? 1), 0) : 1)
  }
  const total = roots.reduce((s, r) => s + (leaves.get(r) ?? 1), 0) || 1
  const pos = new Map<number, { x: number; y: number }>()
  const place = (n: number, a0: number, a1: number) => {
    const a = (a0 + a1) / 2
    // one root: it is the centre and its subtree starts on the first ring
    const r = (depth.get(n)! - (roots.length === 1 ? 1 : 0)) * ring
    pos.set(n, r === 0 ? { x: 0, y: 0 } : { x: Math.cos(a) * r, y: Math.sin(a) * r })
    let at = a0
    const span = a1 - a0
    const own = leaves.get(n) ?? 1
    for (const c of tree.get(n) ?? []) {
      const w = ((leaves.get(c) ?? 1) / own) * span
      place(c, at, at + w)
      at += w
    }
  }
  let at = 0
  for (const r of roots) {
    const w = ((leaves.get(r) ?? 1) / total) * Math.PI * 2
    place(r, at, at + w)
    at += w
  }
  return pos
}
