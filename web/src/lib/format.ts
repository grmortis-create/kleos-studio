import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'
import { formatDistanceToNowStrict } from 'date-fns'
import type { Band } from './types'

/** Merge Tailwind class names. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/** 1284 -> 1,284 · 12_900 -> 12.9K · 4_200_000 -> 4.2M */
export function compact(n: number | undefined | null, digits = 1): string {
  if (n === undefined || n === null || Number.isNaN(n)) return '–'
  const abs = Math.abs(n)
  const fmt = (v: number, s: string) => `${Number(v.toFixed(digits)).toLocaleString('en-US')}${s}`
  if (abs >= 1e9) return fmt(n / 1e9, 'B')
  if (abs >= 1e6) return fmt(n / 1e6, 'M')
  if (abs >= 1e4) return fmt(n / 1e3, 'K')
  return Math.round(n).toLocaleString('en-US')
}

export function num(n: number | undefined | null): string {
  if (n === undefined || n === null) return '–'
  return Math.round(n).toLocaleString('en-US')
}

export function pct(n: number | undefined | null, digits = 0): string {
  if (n === undefined || n === null || Number.isNaN(n)) return '–'
  return `${(n * 100).toFixed(digits)}%`
}

/** Score 1-10 with one decimal ("–" when missing). */
export function score(s: number | undefined | null): string {
  if (!s || s <= 0) return '–'
  return s.toFixed(1)
}

export function usd(n: number | undefined | null): string {
  if (!n) return '$0'
  if (n < 0.01) return `$${n.toFixed(4)}`
  if (n < 1) return `$${n.toFixed(3)}`
  return `$${n.toFixed(2)}`
}

export function ago(iso?: string | null): string {
  if (!iso) return '–'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '–'
  return formatDistanceToNowStrict(d, { addSuffix: true })
}

export function date(iso?: string | null, opts: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', year: 'numeric' }): string {
  if (!iso) return '–'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '–'
  return d.toLocaleDateString('en-GB', opts)
}

export function duration(sec: number): string {
  if (!sec) return '0:00'
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = Math.floor(sec % 60)
  const mm = h ? String(m).padStart(2, '0') : String(m)
  return `${h ? `${h}:` : ''}${mm}:${String(s).padStart(2, '0')}`
}

export function ms(n: number | undefined): string {
  if (!n) return '–'
  if (n < 1000) return `${Math.round(n)} ms`
  return `${(n / 1000).toFixed(1)} s`
}

export function bytes(n: number): string {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB']
  let i = 0
  while (n >= 1024 && i < u.length - 1) {
    n /= 1024
    i++
  }
  return `${n.toFixed(i ? 1 : 0)} ${u[i]}`
}

export function bandOf(s: number | undefined | null): Band {
  const v = s ?? 0
  if (v >= 8) return 'good'
  if (v >= 6) return 'warning'
  if (v >= 4) return 'serious'
  return 'critical'
}

export const BAND_LABEL: Record<Band, string> = {
  good: 'Optimized',
  warning: 'Decent',
  serious: 'Needs work',
  critical: 'Critical',
}

/** CSS color variable of a band (status palette). */
export const BAND_COLOR: Record<Band, string> = {
  good: 'var(--good)',
  warning: 'var(--warning)',
  serious: 'var(--serious)',
  critical: 'var(--critical)',
}

/** The label of a Shorts score (the same limits as internal/shorts Band). */
export function shortsBand(s: number): 'viral' | 'strong' | 'good' | 'average' | 'weak' | 'poor' {
  if (s >= 8.5) return 'viral'
  if (s >= 7) return 'strong'
  if (s >= 6) return 'good'
  if (s >= 5) return 'average'
  if (s >= 3) return 'weak'
  return 'poor'
}

export function bandColor(s: number | undefined | null): string {
  if (!s || s <= 0) return 'var(--fg-3)'
  return BAND_COLOR[bandOf(s)]
}

export function plural(n: number, one: string, many = `${one}s`) {
  return `${num(n)} ${n === 1 ? one : many}`
}

export function youtubeUrl(videoId: string) {
  return `https://www.youtube.com/watch?v=${videoId}`
}

export function channelUrl(channelId: string, handle?: string) {
  return handle ? `https://www.youtube.com/${handle.startsWith('@') ? handle : `@${handle}`}` : `https://www.youtube.com/channel/${channelId}`
}

export function truncate(s: string, n: number) {
  const chars = Array.from(s ?? '')
  return chars.length > n ? `${chars.slice(0, n).join('')}…` : s
}
