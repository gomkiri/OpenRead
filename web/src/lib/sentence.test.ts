import { describe, expect, it } from 'vitest'
import { sentenceOf } from './sentence'

describe('sentenceOf', () => {
  it('reads the complete sentence from any tagged word and decodes entities', () => {
    const chapter = document.createElement('article')
    chapter.setAttribute('data-chapter', '')
    chapter.innerHTML = `<p><span data-s="0">Fish</span> &amp; <em><span data-s="0">chips</span></em>!
      <span data-s="1">Next</span>.</p>`
    expect(sentenceOf(chapter.querySelector<HTMLElement>('em span')!)).toBe('Fish & chips!')
  })

  it('keeps trailing punctuation when the last sentence spans several blocks', () => {
    const chapter = document.createElement('article')
    chapter.setAttribute('data-chapter', '')
    chapter.innerHTML = `<p><span data-s="2">First</span> </p>
      <p><em><span data-s="2">last</span></em>!</p><p>…</p>`
    const sentence = sentenceOf(chapter.querySelector<HTMLElement>('em span')!)
    expect(sentence.replace(/\s+/g, ' ')).toBe('First last!')
  })

  it('handles a final word that is the last child of the block', () => {
    const block = document.createElement('p')
    block.innerHTML = '<span data-s="0">End</span>'
    expect(sentenceOf(block.querySelector('span')!)).toBe('End')
  })

  it('keeps opening quotes with the sentence they introduce', () => {
    const block = document.createElement('p')
    block.innerHTML = '“<span data-s="0">Go</span>!” “<em><span data-s="1">Wait</span></em>!”'
    expect(sentenceOf(block.querySelector('span')!)).toBe('“Go!”')
    expect(sentenceOf(block.querySelector<HTMLElement>('em span')!)).toBe('“Wait!”')
  })
})
