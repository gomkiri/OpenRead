// Keep these boundaries aligned with the chapter annotator.
const BLOCK = 'address, article, aside, blockquote, dd, details, div, dl, dt, fieldset, figcaption, figure, '
  + 'footer, form, h1, h2, h3, h4, h5, h6, header, hgroup, hr, li, main, nav, ol, p, pre, section, '
  + 'summary, table, td, th, tr, ul, [data-chapter]'

function sentenceStart(word: HTMLElement, scope: Element): { node: Node; offset: number } {
  let start: Node = word
  // Opening quotes can sit outside an inline element that wraps the first word.
  while (!start.previousSibling && start.parentNode && start.parentNode !== scope) {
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
  const scope = span.closest(BLOCK) ?? span.parentElement
  if (sentence === undefined || !scope) return fallback

  // Saved chapters may reuse a sentence index across multiple blocks.
  const elements = [...scope.querySelectorAll<HTMLElement>(`span[data-s], ${BLOCK}`)]
    .filter((element) => (element.parentElement?.closest(BLOCK) ?? scope) === scope)
  const index = elements.indexOf(span)
  if (index === -1) return fallback
  const inSentence = (element: HTMLElement | undefined) =>
    element?.dataset.s === sentence && !element.matches(BLOCK)

  let first = index
  let after = index + 1
  while (inSentence(elements[first - 1])) first--
  while (inSentence(elements[after])) after++

  const range = span.ownerDocument.createRange()
  const start = sentenceStart(elements[first], scope)
  range.setStart(start.node, start.offset)
  const next = elements[after]
  if (!next) {
    range.setEnd(scope, scope.childNodes.length)
  } else if (next.matches(BLOCK)) {
    range.setEndBefore(next)
  } else {
    const end = sentenceStart(next, scope)
    range.setEnd(end.node, end.offset)
  }
  return range.toString().trim()
}
