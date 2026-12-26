import { describe, expect, it } from 'vitest'
import { DEFAULT_LEVEL, includedLevels, levelIndex, lowestLevel } from './levels'

describe('vocabulary levels', () => {
  it('includes the selected level and every easier level in order', () => {
    expect(includedLevels('gk')).toEqual(['gk'])
    expect(includedLevels('cet6')).toEqual(['gk', 'cet4', 'cet6'])
    expect(includedLevels('gre')).toEqual(['gk', 'cet4', 'cet6', 'ky', 'toefl', 'ielts', 'gre'])
    expect(levelIndex('ky')).toBe(3)
    expect(levelIndex('unknown')).toBe(-1)
  })

  it('uses the default levels for an unknown selection', () => {
    expect(DEFAULT_LEVEL).toBe('cet4')
    expect(includedLevels('unknown')).toEqual(['gk', 'cet4'])
  })

  it('finds the easiest known level regardless of tag order or whitespace', () => {
    expect(lowestLevel('cet6 gk cet4')).toBe('gk')
    expect(lowestLevel('ky   unknown\tcet6')).toBe('cet6')
  })

  it('returns null when there are no known tags', () => {
    expect(lowestLevel('')).toBeNull()
    expect(lowestLevel(' \t ')).toBeNull()
    expect(lowestLevel('zk oxford3000')).toBeNull()
  })
})
