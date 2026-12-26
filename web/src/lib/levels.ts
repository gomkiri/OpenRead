import type { Preferences } from '../api/types'

export interface LevelDef {
  tag: Preferences['level']
  label: string
  color: string
}

// Vocabulary levels from easiest to hardest.
export const LEVELS: LevelDef[] = [
  { tag: 'gk', label: '高中', color: 'var(--gh-green)' },
  { tag: 'cet4', label: '四级', color: 'var(--gh-blue)' },
  { tag: 'cet6', label: '六级', color: 'var(--gh-orange)' },
  { tag: 'ky', label: '考研', color: 'var(--gh-purple)' },
  { tag: 'toefl', label: '托福', color: 'var(--gh-teal)' },
  { tag: 'ielts', label: '雅思', color: 'var(--gh-pink)' },
  { tag: 'gre', label: 'GRE', color: 'var(--gh-fg)' },
]

export const DEFAULT_LEVEL = 'cet4'

export function levelIndex(tag: string): number {
  return LEVELS.findIndex((level) => level.tag === tag)
}

export function includedLevels(level: string): string[] {
  const selectedIndex = levelIndex(level)
  const lastIndex = selectedIndex === -1 ? levelIndex(DEFAULT_LEVEL) : selectedIndex
  return LEVELS.slice(0, lastIndex + 1).map(({ tag }) => tag)
}

export function lowestLevel(dataL: string): string | null {
  let lowestIndex = LEVELS.length
  for (const tag of dataL.split(/\s+/)) {
    const index = levelIndex(tag)
    if (index >= 0 && index < lowestIndex) lowestIndex = index
  }
  return LEVELS[lowestIndex]?.tag ?? null
}
