import { ref, shallowRef } from 'vue'
import { ApiError, api } from '../api/client'
import type { Explanation, WordInfo } from '../api/types'
import { sentenceOf } from './sentence'

type Lookup = {
  kind: 'word'
  word: string
  info: WordInfo | null
} | {
  kind: 'sentence'
  sentence: string
  translation: string | null
}

function message(cause: unknown, status: number, fallback: string, special: string) {
  return cause instanceof ApiError && cause.status === status ? special : fallback
}

function dictionaryError(cause: unknown): string {
  if (!(cause instanceof ApiError) || cause.status !== 404) return '查词失败，请重试。'
  return cause.message === 'dictionary not loaded' ? '本地词典尚未导入。' : '词典未收录。'
}

function wordAt(event: Event): HTMLElement | null {
  const target = event.target
  if (!(target instanceof Element) || target.closest('a')) return null
  return target.closest<HTMLElement>('span[data-w]')
}

export function useReaderLookup(explicitOnline = false) {
  const result = ref<Lookup | null>(null)
  const selected = shallowRef<HTMLElement | null>(null)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const wordTranslation = ref<string | null>(null)
  const wordTranslationError = ref<string | null>(null)
  const explanation = ref<Explanation | null>(null)
  const explaining = ref(false)
  const explainError = ref<string | null>(null)
  const pressing = ref(false)
  let request = 0
  let clickTimer: number | undefined
  let pressTimer: number | undefined
  let touch: { id: number; x: number; y: number } | null = null
  let suppressClick = false

  function cancelPress() {
    window.clearTimeout(pressTimer)
    touch = null
    pressing.value = false
  }

  function close() {
    request++
    window.clearTimeout(clickTimer)
    cancelPress()
    selected.value?.classList.remove('reader-word-selected')
    selected.value = null
    result.value = null
    loading.value = false
    error.value = null
    wordTranslation.value = null
    wordTranslationError.value = null
    explanation.value = null
    explaining.value = false
    explainError.value = null
  }

  async function translateMissingWord(word: string, id: number) {
    try {
      const { translation } = await api.translate(word)
      if (id !== request) return
      wordTranslation.value = translation.trim() || null
      if (!wordTranslation.value) wordTranslationError.value = '机器翻译未返回结果。'
    } catch (cause) {
      if (id === request) {
        wordTranslationError.value = message(cause, 409, '机器翻译失败，请重试。', '翻译服务尚未配置。')
      }
    }
  }

  async function open(span: HTMLElement, kind: Lookup['kind']) {
    close()
    const word = span.dataset.w ?? ''
    const sentence = kind === 'sentence' ? sentenceOf(span) : ''
    if ((kind === 'word' && !word) || (kind === 'sentence' && !sentence)) return

    const id = request
    selected.value = span
    span.classList.add('reader-word-selected')
    result.value = kind === 'word' ? { kind, word, info: null } : { kind, sentence, translation: null }
    loading.value = true
    try {
      if (kind === 'word') {
        const info = await api.lookup(word)
        if (id === request) result.value = { kind, word, info }
      } else if (!explicitOnline) {
        const { translation } = await api.translate(sentence)
        if (id === request) result.value = { kind, sentence, translation }
      }
    } catch (cause) {
      if (id !== request) return
      if (kind === 'word') {
        error.value = dictionaryError(cause)
        if (!explicitOnline && cause instanceof ApiError && cause.status === 404
          && (cause.message === 'word not found' || cause.message === 'dictionary not loaded')) {
          await translateMissingWord(word, id)
        }
      } else {
        error.value = message(cause, 409, '翻译失败，请重试。', '翻译服务尚未配置。')
      }
    } finally {
      if (id === request) loading.value = false
    }
  }

  async function translateCurrent() {
    const current = result.value
    if (!current || loading.value) return
    const id = request
    loading.value = true
    try {
      if (current.kind === 'word') {
        wordTranslationError.value = null
        await translateMissingWord(current.word, id)
      } else {
        error.value = null
        const { translation } = await api.translate(current.sentence)
        if (id === request) result.value = { ...current, translation }
      }
    } catch (cause) {
      if (id === request) error.value = message(cause, 409, '翻译失败，请重试。', '翻译服务尚未配置。')
    } finally {
      if (id === request) loading.value = false
    }
  }

  async function explain() {
    const lookup = result.value
    if (lookup?.kind !== 'sentence' || explaining.value || explanation.value) return
    const id = request
    explaining.value = true
    explainError.value = null
    try {
      const response = await api.explain(lookup.sentence)
      if (id === request) explanation.value = response
    } catch (cause) {
      if (id === request) explainError.value = message(cause, 409, 'AI 精讲失败，请重试。', 'AI 精讲服务尚未配置。')
    } finally {
      if (id === request) explaining.value = false
    }
  }

  function click(event: MouseEvent) {
    const word = wordAt(event)
    if (!word || suppressClick || result.value) return
    window.clearTimeout(clickTimer)
    clickTimer = window.setTimeout(() => { void open(word, 'word') }, 250)
  }

  function translate(span: HTMLElement) {
    window.getSelection()?.removeAllRanges()
    void open(span, 'sentence')
  }

  function translateSelected() {
    if (selected.value) translate(selected.value)
  }

  function doubleClick(event: MouseEvent) {
    const word = wordAt(event)
    if (!word || suppressClick) return
    event.preventDefault()
    translate(word)
  }

  function pointerDown(event: PointerEvent) {
    if (!event.isPrimary || event.button !== 0) return
    suppressClick = false
    const word = wordAt(event)
    if (event.pointerType !== 'touch' || !word) return

    window.clearTimeout(clickTimer)
    touch = { id: event.pointerId, x: event.clientX, y: event.clientY }
    pressing.value = true
    pressTimer = window.setTimeout(() => {
      suppressClick = true
      translate(word)
    }, 500)
  }

  function pointerMove(event: PointerEvent) {
    if (touch?.id !== event.pointerId) return
    if (Math.hypot(event.clientX - touch.x, event.clientY - touch.y) > 8) {
      suppressClick = true
      cancelPress()
    }
  }

  function pointerEnd(event: PointerEvent) {
    if (touch?.id === event.pointerId) cancelPress()
  }

  function contextMenu(event: MouseEvent) {
    if (pressing.value || suppressClick) event.preventDefault()
  }

  return {
    result, loading, error, wordTranslation, wordTranslationError, explanation, explaining, explainError, pressing,
    close, explain, translateCurrent, translateSelected, click, doubleClick, pointerDown, pointerMove, pointerEnd, contextMenu,
  }
}
