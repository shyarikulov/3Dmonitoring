import { create } from 'zustand'
import type { Me } from './types'

export type Lang = 'uz' | 'en'
export type Theme = 'dark' | 'light'

export interface FeedItem {
  id: number
  at: number
  type: string
  text: string
  tone: 'ok' | 'bad' | 'warn' | 'info'
  deviceId?: number
  sim?: boolean
}

export interface Toast {
  id: number
  text: string
  tone: 'ok' | 'bad'
}

function load<T extends string>(k: string, def: T): T {
  try {
    return (localStorage.getItem(k) as T) || def
  } catch {
    return def
  }
}
function save(k: string, v: string) {
  try {
    localStorage.setItem(k, v)
  } catch {
    /* storage unavailable */
  }
}

interface AppState {
  me: Me | null
  booted: boolean
  setMe: (m: Me | null) => void
  lang: Lang
  setLang: (l: Lang) => void
  theme: Theme
  setTheme: (t: Theme) => void
  wsState: 'connecting' | 'open' | 'closed'
  setWs: (s: AppState['wsState']) => void
  feed: FeedItem[]
  pushFeed: (f: Omit<FeedItem, 'id' | 'at'>) => void
  selectedDevice: number | null
  openDevice: (id: number | null) => void
  toasts: Toast[]
  toast: (text: string, tone?: Toast['tone']) => void
}

let seq = 0

export const useApp = create<AppState>((set) => ({
  me: null,
  booted: false,
  setMe: (me) => set({ me, booted: true }),
  lang: load<Lang>('lang', 'uz'),
  setLang: (lang) => {
    save('lang', lang)
    document.documentElement.lang = lang
    set({ lang })
  },
  theme: load<Theme>('theme', 'dark'),
  setTheme: (theme) => {
    save('theme', theme)
    document.documentElement.classList.toggle('dark', theme === 'dark')
    set({ theme })
  },
  wsState: 'closed',
  setWs: (wsState) => set({ wsState }),
  feed: [],
  pushFeed: (f) => set((s) => ({ feed: [{ ...f, id: ++seq, at: Date.now() }, ...s.feed].slice(0, 300) })),
  selectedDevice: null,
  openDevice: (selectedDevice) => set({ selectedDevice }),
  toasts: [],
  toast: (text, tone = 'ok') => {
    const id = ++seq
    set((s) => ({ toasts: [...s.toasts, { id, text, tone }] }))
    setTimeout(() => set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) })), 4500)
  },
}))

export const can = (me: Me | null, role: 'operator' | 'admin') => {
  if (!me) return false
  if (role === 'admin') return me.role === 'admin'
  return me.role === 'admin' || me.role === 'operator'
}
