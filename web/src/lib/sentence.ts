const BLOCK = 'p, div, li, blockquote, h1, h2, h3, h4, h5, h6, [data-chapter]'

function sentenceStart(word: HTMLElement, scope: Element): { node: Node; offset: number } {
  const block = word.closest(BLOCK)
  let start: Node = word
  // Opening quotes can sit outside an inline element that wraps the first word.
  while (!start.previousSibling && start.parentNode && start.parentNode !== block && start.parentNode !== scope) {
    start = start.parentNode
  }
  const previous = start.previousSibling
  if (previous?.nodeType === Node.TEXT_NODE) {
    const text = previous.textContent ?? ''
    const opening = /(?:^|\s)(["'“‘«‹(\[{]+)$/.exec(text)
    if (opening) return { node: previous, offset: text.length - opening[1].length }
  }
  const parent = word.parentNode!
  return { node: parent, offset: Array.from(parent.childNodes).indexOf(word) }
}

/** Reads a sentence from the annotated DOM, including punctuation between words. */
export function sentenceOf(span: HTMLElement): string {
  const fallback = span.textContent ?? ''
  const sentence = span.dataset.s
  const scope = span.closest('[data-chapter]') ?? span.closest(BLOCK) ?? span.parentElement
  if (sentence === undefined || !scope) return fallback

  const words = [...scope.querySelectorAll<HTMLElement>('span[data-s]')]
  const firstIndex = words.findIndex((word) => word.dataset.s === sentence)
  if (firstIndex === -1) return fallback

  const first = words[firstIndex]
  const nextIndex = words.findIndex((word, index) => index > firstIndex && word.dataset.s !== sentence)
  const last = words[nextIndex === -1 ? words.length - 1 : nextIndex - 1]
  const block = last.closest(BLOCK)
  const endBlock = block && scope.contains(block) ? block : scope
  const next = words[nextIndex]

  const range = span.ownerDocument.createRange()
  const start = sentenceStart(first, scope)
  range.setStart(start.node, start.offset)
  if (next && endBlock.contains(next)) {
    const end = sentenceStart(next, scope)
    range.setEnd(end.node, end.offset)
  } else {
    range.setEnd(endBlock, endBlock.childNodes.length)
  }
  return range.toString().trim()
}
