import { describe, expect, it } from 'vitest'
import { applyUnderlines, clearUnderlines } from './annotate'
import { includedLevels } from './levels'

describe('chapter underlines', () => {
  it('uses each word’s easiest level and skips words outside the selection', () => {
    const chapter = document.createElement('article')
    chapter.innerHTML = `
      <span data-l="ky gk cet4">word</span>
      <span data-l="cet6">example</span>
      <span data-l="gre">obscure</span>
      <span data-l="">untagged</span>
      <span data-l="unknown">unknown</span>
    `
    const words = chapter.querySelectorAll('span')

    applyUnderlines(chapter, includedLevels('cet6'))
    expect([...words].map((word) => word.className)).toEqual(['lv-gk', 'lv-cet6', '', '', ''])

    applyUnderlines(chapter, includedLevels('gk'))
    expect([...words].map((word) => word.className)).toEqual(['lv-gk', '', '', '', ''])
  })

  it('replaces and clears adjacent underline classes while preserving other classes', () => {
    const chapter = document.createElement('article')
    chapter.innerHTML = '<span class="word lv-cet6 lv-ky" data-l="cet4">example</span>'
    const word = chapter.querySelector('span')!

    applyUnderlines(chapter, includedLevels('cet4'))
    expect(word.className).toBe('word lv-cet4')

    word.classList.add('lv-ky')
    clearUnderlines(chapter)
    expect(word.className).toBe('word')
  })
})
