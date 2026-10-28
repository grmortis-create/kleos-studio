import type { Creator, Element } from '@/lib/types'

export type TabKey = 'overview' | 'performance' | 'videos' | 'social' | 'links' | 'thumbnails' | 'keywords' | 'plan' | 'brief' | 'activity'

export const TAB_KEYS: TabKey[] = ['overview', 'performance', 'videos', 'social', 'links', 'thumbnails', 'keywords', 'plan', 'brief', 'activity']

/** Switch tab; `extra` search params are set on the new URL (e.g. { el: 'thumbnail' }). */
export type GoToTab = (tab: TabKey, extra?: Record<string, string>) => void

export interface TabProps {
  creator: Creator
  onTab: GoToTab
}

/** Where an element score leads to in the profile. */
export function tabForElement(el: Element): { tab: TabKey; extra?: Record<string, string> } {
  switch (el) {
    case 'thumbnail':
      return { tab: 'thumbnails' }
    case 'links':
      return { tab: 'links' }
    case 'tags':
      return { tab: 'videos', extra: { el: 'tags' } }
    case 'channel':
      return { tab: 'overview', extra: { focus: 'channel' } }
    default:
      return { tab: 'videos', extra: { el } }
  }
}

/** "Show videos" for an issue: the Videos tab ranked worst-first by that element. */
export function videosForElement(el: Element): { tab: TabKey; extra?: Record<string, string> } {
  return el === 'channel' ? { tab: 'overview', extra: { focus: 'channel' } } : { tab: 'videos', extra: { el } }
}
