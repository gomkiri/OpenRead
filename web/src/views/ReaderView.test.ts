import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { ApiError, api } from '../api/client'
import type { ChapterContent, Preferences, Progress } from '../api/types'
import { router as appRouter } from '../router'
import { useAuthStore } from '../stores/auth'

enableAutoUnmount(afterEach)

const toc = [
  { index: 0, title: 'Chapter one' },
  { index: 1, title: 'Chapter two' },
  { index: 2, title: 'Chapter three' },
]
const firstChapter: ChapterContent = {
  title: toc[0].title,
  html: '<p><span data-s="0" data-l="ky cet4" data-w="Start">Start</span>. '
    + '<span data-s="1" data-l="cet6" data-w="Then">Then</span>. '
    + '<span data-s="2" data-w="After">After</span>. <span data-s="3" data-w="End">End</span>.</p>',
}
const secondChapter: ChapterContent = {
  title: toc[1].title,
  html: '<p><span data-s="0">Next</span>. <span data-s="1">Again</span>.</p>',
}
const defaults: Preferences = {
  font_size: 17, line_height: 1.85, para_gap: 1, page_width: 42, theme: 'light', level: 'cet4',
}

const scrollIntoView = vi.fn()
const dialogMethods = {
  showModal(this: HTMLDialogElement) { this.open = true },
  close(this: HTMLDialogElement) { this.open = false },
}

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { configurable: true, value: scrollIntoView })
  for (const [name, value] of Object.entries(dialogMethods)) {
    Object.defineProperty(HTMLDialogElement.prototype, name, { configurable: true, value })
  }
})

afterAll(() => {
  Reflect.deleteProperty(HTMLElement.prototype, 'scrollIntoView')
  for (const name of Object.keys(dialogMethods)) Reflect.deleteProperty(HTMLDialogElement.prototype, name)
})

function makeReaderRouter() {
  return createRouter({ history: createMemoryHistory(), routes: appRouter.options.routes })
}

async function mountReader() {
  const router = makeReaderRouter()
  await router.push('/book/7')
  const wrapper = mount(App, { global: { plugins: [createPinia(), router] } })
  await flushPromises()
  return { wrapper, router }
}

function rect(top: number, bottom: number): DOMRect {
  return new DOMRect(0, top, 200, bottom - top)
}

describe('ReaderView', () => {
  beforeEach(() => {
    scrollIntoView.mockClear()
    vi.spyOn(api, 'toc').mockResolvedValue(toc)
    vi.spyOn(api, 'getProgress').mockResolvedValue({ chapter_idx: 0, sentence_idx: 0, percent: 0 })
    vi.spyOn(api, 'chapter').mockImplementation(async (_, index) => index === 1 ? secondChapter : firstChapter)
    vi.spyOn(api, 'putProgress').mockImplementation(async (_, progress) => progress)
    vi.spyOn(api, 'getPreferences').mockResolvedValue(defaults)
    vi.spyOn(api, 'putPreferences').mockImplementation(async (patch) => ({ ...defaults, ...patch }))
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('renders chapter markup and applies the default vocabulary underlines', async () => {
    const { wrapper } = await mountReader()
    expect(wrapper.get('h1').text()).toBe('Chapter one')
    expect(wrapper.get('[data-chapter] p .lv-cet4').text()).toBe('Start')
    expect(wrapper.get('[aria-label="阅读设置"]').attributes('disabled')).toBeUndefined()
    expect(api.putProgress).not.toHaveBeenCalled()
  })

  it('updates vocabulary markings and reading appearance through the panels', async () => {
    const { wrapper } = await mountReader()
    await wrapper.get('[aria-label="词汇等级"]').trigger('click')
    const sixthLevel = wrapper.findAll('.level-options button').find((item) => item.text() === '六级')!
    await sixthLevel.trigger('click')
    expect(wrapper.get('[data-w="Then"]').classes()).toContain('lv-cet6')
    expect(api.putPreferences).toHaveBeenCalledWith({ level: 'cet6' })

    await wrapper.get('[aria-label="阅读设置"]').trigger('click')
    await wrapper.get('input[value="dark"]').setValue(true)
    expect(wrapper.get('.reader-page').classes()).toContain('theme-dark')
    expect(api.putPreferences).toHaveBeenCalledWith({ theme: 'dark' })
  })

  it('waits 250ms to look up a single click and handles unknown words', async () => {
    const lookup = vi.spyOn(api, 'lookup').mockRejectedValue(new ApiError(404, 'word not found'))
    const { wrapper } = await mountReader()
    vi.useFakeTimers()
    await wrapper.get('[data-w="Start"]').trigger('click')
    await vi.advanceTimersByTimeAsync(249)
    expect(lookup).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(lookup).toHaveBeenCalledExactlyOnceWith('Start')
    expect(wrapper.get('[aria-label="词义"]').text()).toContain('词典未收录')
  })

  it('offers sentence translation from the word sheet when the local dictionary is empty', async () => {
    vi.spyOn(api, 'lookup').mockRejectedValue(new ApiError(404, 'dictionary not loaded'))
    const translate = vi.spyOn(api, 'translate').mockResolvedValue({ translation: '开始。' })
    const { wrapper } = await mountReader()
    vi.useFakeTimers()
    await wrapper.get('[data-w="Start"]').trigger('click')
    await vi.advanceTimersByTimeAsync(250)
    const sheet = wrapper.get('[aria-label="词义"]')
    expect(sheet.text()).toContain('本地词典尚未导入')
    await sheet.get('button').trigger('click')
    await flushPromises()
    expect(translate).toHaveBeenCalledExactlyOnceWith('Start.')
    expect(wrapper.get('[aria-label="句子翻译"]').text()).toContain('开始。')
  })

  it('cancels lookup on double click and waits until requested to explain', async () => {
    const lookup = vi.spyOn(api, 'lookup')
    const translate = vi.spyOn(api, 'translate').mockResolvedValue({ translation: '开始。' })
    const explain = vi.spyOn(api, 'explain').mockResolvedValue({ structure: '结构说明', collocations: '' })
    const { wrapper } = await mountReader()
    vi.useFakeTimers()
    const word = wrapper.get('[data-w="Start"]')
    await word.trigger('click')
    await word.trigger('dblclick')
    await vi.advanceTimersByTimeAsync(250)
    expect(lookup).not.toHaveBeenCalled()
    expect(translate).toHaveBeenCalledExactlyOnceWith('Start.')
    expect(explain).not.toHaveBeenCalled()
    await wrapper.get('[aria-label="句子翻译"] button').trigger('click')
    await flushPromises()
    expect(explain).toHaveBeenCalledExactlyOnceWith('Start.')
    expect(wrapper.get('.explanation').text()).toContain('句子结构结构说明固定搭配暂无')

    const sheet = wrapper.get('.bottom-sheet')
    await sheet.trigger('click')
    expect(sheet.attributes('open')).toBeDefined()
    await sheet.trigger('pointerdown')
    await sheet.trigger('click')
    await flushPromises()
    expect(sheet.attributes('open')).toBeUndefined()
  })

  it('opens the saved chapter and scrolls to the saved sentence', async () => {
    vi.mocked(api.getProgress).mockResolvedValue({ chapter_idx: 1, sentence_idx: 1, percent: 50 })
    const { wrapper } = await mountReader()
    expect(api.chapter).toHaveBeenCalledExactlyOnceWith(7, 1)
    expect(scrollIntoView).toHaveBeenCalledExactlyOnceWith({ block: 'start' })
    expect(scrollIntoView.mock.contexts[0]).toBe(wrapper.get('[data-s="1"]').element)
    expect(api.putProgress).not.toHaveBeenCalled()
  })

  it('falls back to the chapter start when the saved sentence is missing', async () => {
    vi.mocked(api.getProgress).mockResolvedValue({ chapter_idx: 1, sentence_idx: 21, percent: 50 })
    const { wrapper } = await mountReader()
    expect(wrapper.get('h1').text()).toBe('Chapter two')
    expect(wrapper.get('.reader-scroll').element.scrollTop).toBe(0)
    expect(scrollIntoView).not.toHaveBeenCalled()
  })

  it('debounces scrolling and uses the top visible sentence and estimated book length', async () => {
    const { wrapper } = await mountReader()
    vi.useFakeTimers()
    const scroll = wrapper.get<HTMLElement>('.reader-scroll')
    vi.spyOn(scroll.element, 'getBoundingClientRect').mockReturnValue(rect(60, 660))
    const words = wrapper.findAll('[data-s]')
    vi.spyOn(words[0].element, 'getBoundingClientRect').mockReturnValue(rect(35, 55))
    vi.spyOn(words[1].element, 'getBoundingClientRect').mockReturnValue(rect(55, 75))

    scroll.element.scrollTop = 10
    await scroll.trigger('scroll')
    await vi.advanceTimersByTimeAsync(500)
    scroll.element.scrollTop = 12
    await scroll.trigger('scroll')
    await vi.advanceTimersByTimeAsync(799)
    expect(api.putProgress).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)

    expect(api.putProgress).toHaveBeenCalledExactlyOnceWith(7, {
      chapter_idx: 0, sentence_idx: 1, percent: expect.closeTo(100 / 12),
    })
  })

  it('shows the directory and keeps the old chapter until the next one is ready', async () => {
    let finishChapter!: (content: ChapterContent) => void
    vi.mocked(api.chapter).mockResolvedValueOnce(firstChapter)
      .mockImplementationOnce(() => new Promise((resolve) => { finishChapter = resolve }))
    const { wrapper } = await mountReader()
    await wrapper.get('[aria-label="章节目录"]').trigger('click')
    const drawer = wrapper.get('dialog')
    expect(drawer.get('a').attributes('href')).toBe('/')
    const options = drawer.findAll('li button')
    expect(options.map((item) => item.text())).toEqual(toc.map(({ title }) => title))
    expect(options[0].attributes('aria-current')).toBe('location')

    await options[1].trigger('click')
    expect(wrapper.get('h1').text()).toBe('Chapter one')
    expect(api.putProgress).not.toHaveBeenCalled()
    finishChapter(secondChapter)
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('Chapter two')
    expect(wrapper.get('.reader-scroll').element.scrollTop).toBe(0)
    expect(api.putProgress).toHaveBeenCalledExactlyOnceWith(7, {
      chapter_idx: 1, sentence_idx: 0, percent: (4 / 9) * 100,
    })
  })

  it('keeps chapter changes ordered behind a scroll save already in flight', async () => {
    let finishSave!: (progress: Progress) => void
    vi.mocked(api.putProgress).mockImplementationOnce(
      () => new Promise((resolve) => { finishSave = resolve }),
    )
    const { wrapper } = await mountReader()
    vi.useFakeTimers()
    const scroll = wrapper.get<HTMLElement>('.reader-scroll')
    scroll.element.scrollTop = 20
    await scroll.trigger('scroll')
    await vi.advanceTimersByTimeAsync(800)

    await wrapper.get('[aria-label="章节目录"]').trigger('click')
    await wrapper.findAll('dialog li button')[1].trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Chapter two')
    expect(api.putProgress).toHaveBeenCalledTimes(1)

    finishSave({ chapter_idx: 0, sentence_idx: 0, percent: 0 })
    await flushPromises()
    expect(api.putProgress).toHaveBeenCalledTimes(2)
    expect(api.putProgress).toHaveBeenLastCalledWith(7, {
      chapter_idx: 1, sentence_idx: 0, percent: (4 / 9) * 100,
    })
  })

  it('keeps the displayed percentage from dropping when a later chapter is longer than estimated', async () => {
    vi.mocked(api.getProgress).mockResolvedValue({ chapter_idx: 0, sentence_idx: 3, percent: 25 })
    vi.mocked(api.chapter).mockResolvedValueOnce(firstChapter).mockResolvedValueOnce({
      ...secondChapter,
      html: '<p><span data-s="0">Start</span>. <span data-s="99">End</span>.</p>',
    })
    const { wrapper } = await mountReader()
    await wrapper.get('[aria-label="章节目录"]').trigger('click')
    await wrapper.findAll('dialog li button')[1].trigger('click')
    await flushPromises()
    expect(api.putProgress).toHaveBeenCalledExactlyOnceWith(7, {
      chapter_idx: 1, sentence_idx: 0, percent: 25,
    })
  })

  it('retries a failed chapter change without replacing the old chapter prematurely', async () => {
    vi.mocked(api.chapter).mockResolvedValueOnce(firstChapter).mockRejectedValueOnce(new Error('network'))
    const { wrapper } = await mountReader()
    await wrapper.get('[aria-label="章节目录"]').trigger('click')
    await wrapper.findAll('dialog li button')[1].trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Chapter one')
    expect(api.putProgress).not.toHaveBeenCalled()

    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Chapter two')
    expect(api.putProgress).toHaveBeenCalledTimes(1)
  })

  it('ignores a chapter response belonging to a previous book', async () => {
    let finishChapter!: (content: ChapterContent) => void
    vi.mocked(api.chapter).mockImplementationOnce(() => new Promise((resolve) => { finishChapter = resolve }))
    const router = makeReaderRouter()
    await router.push('/book/7')
    const wrapper = mount(App, { global: { plugins: [createPinia(), router] } })
    await flushPromises()

    vi.mocked(api.chapter).mockResolvedValueOnce({ ...secondChapter, title: 'Another book' })
    await router.push('/book/9')
    await flushPromises()
    finishChapter(firstChapter)
    await flushPromises()

    expect(api.getProgress).toHaveBeenLastCalledWith(9)
    expect(wrapper.get('h1').text()).toBe('Another book')
  })

  it('opens from the bookshelf and flushes a pending save before returning', async () => {
    const router = makeReaderRouter()
    const pinia = createPinia()
    useAuthStore(pinia).user = { id: 1, username: 'reader', role: 'reader' }
    let stored: Progress = { chapter_idx: 0, sentence_idx: 0, percent: 0 }
    vi.mocked(api.putProgress).mockImplementation(async (_, progress) => {
      stored = progress
      return progress
    })
    vi.spyOn(api, 'books').mockImplementation(async () => [
      { id: 7, title: 'A Book', author: 'An Author', has_cover: false, ...stored },
    ])
    await router.push('/')
    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await flushPromises()
    await wrapper.get('.book-link').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/book/7')

    const words = wrapper.findAll('[data-s]')
    const scroll = wrapper.get<HTMLElement>('.reader-scroll')
    vi.spyOn(scroll.element, 'getBoundingClientRect').mockReturnValue(rect(60, 660))
    vi.spyOn(words[0].element, 'getBoundingClientRect').mockReturnValue(rect(30, 45))
    vi.spyOn(words[1].element, 'getBoundingClientRect').mockReturnValue(rect(45, 60))
    vi.spyOn(words[2].element, 'getBoundingClientRect').mockReturnValue(rect(60, 75))
    vi.useFakeTimers()
    scroll.element.scrollTop = 40
    await scroll.trigger('scroll')
    expect(api.putProgress).not.toHaveBeenCalled()
    await wrapper.get('[aria-label="章节目录"]').trigger('click')
    await wrapper.get('dialog a').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/')
    expect(wrapper.get('.progress-label').text()).toBe('已读 17%')
  })
})
