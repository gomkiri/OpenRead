import { lowestLevel } from './levels'

function removeUnderlineClasses(span: HTMLElement): void {
  // Snapshot the tokens before removing them so adjacent classes aren't skipped.
  const classes = [...span.classList].filter((name) => name.startsWith('lv-'))
  span.classList.remove(...classes)
}

export function applyUnderlines(container: HTMLElement, included: string[]): void {
  const includedTags = new Set(included)
  for (const span of container.querySelectorAll<HTMLElement>('span[data-l]')) {
    removeUnderlineClasses(span)
    const tag = lowestLevel(span.dataset.l ?? '')
    if (tag && includedTags.has(tag)) span.classList.add(`lv-${tag}`)
  }
}

export function clearUnderlines(container: HTMLElement): void {
  for (const span of container.querySelectorAll<HTMLElement>('span[data-l]')) {
    removeUnderlineClasses(span)
  }
}
