import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { ApiError, api } from '../api/client'
import type { BookMeta, User } from '../api/types'
import { router as appRouter } from '../router'
import { useAuthStore } from '../stores/auth'
import LibraryView from './LibraryView.vue'
import librarySource from './LibraryView.vue?raw'

const admin: User = { id: 1, username: 'admin', role: 'admin' }
const reader: User = { id: 2, username: 'reader', role: 'reader' }

function cssBlock(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const match = librarySource.match(new RegExp(`${escaped}\\s*\\{([^}]*)\\}`))
  expect(match, `no CSS rule for ${selector}`).not.toBeNull()
  return match![1]
}

function makeBook(overrides: Partial<BookMeta> = {}): BookMeta {
  return {
    id: 1,
    title: 'A Book',
    author: 'An Author',
    has_cover: true,
    chapter_idx: 0,
    sentence_idx: 0,
    percent: 0,
    ...overrides,
  }
}

function setupPinia(user: User) {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuthStore(pinia).user = user
  return pinia
}

async function mountView(user: User): Promise<VueWrapper> {
  const pinia = setupPinia(user)
  const router = createRouter({ history: createMemoryHistory(), routes: appRouter.options.routes })
  await router.push('/')
  const wrapper = mount(LibraryView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return wrapper
}

async function mountLibrary(user: User, books: BookMeta[]): Promise<VueWrapper> {
  vi.mocked(api.books).mockResolvedValue(books)
  return mountView(user)
}

describe('LibraryView', () => {
  beforeEach(() => {
    vi.spyOn(api, 'books').mockResolvedValue([])
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('truncates long titles with ellipsis instead of wrapping', async () => {
    const longTitle = 'A Very Long Book Title That Would Normally Wrap Onto Several Lines'
    const longAuthor = 'An Author With An Equally Unreasonably Long Name'
    const wrapper = await mountLibrary(reader, [makeBook({ title: longTitle, author: longAuthor })])

    const title = wrapper.find('.book-title')
    expect(title.exists()).toBe(true)
    expect(title.classes()).toContain('book-title')
    expect(title.text()).toBe(longTitle)
    expect(title.attributes('title')).toBe(longTitle)

    const author = wrapper.find('.book-author')
    expect(author.exists()).toBe(true)
    expect(author.classes()).toContain('book-author')
    expect(author.text()).toBe(longAuthor)
    expect(author.attributes('title')).toBe(longAuthor)
    wrapper.unmount()
  })

  it('pins the single-line ellipsis and alignment rules in the component stylesheet', () => {
    for (const selector of ['.book-title', '.book-author']) {
      const block = cssBlock(selector)
      expect(block).toContain('white-space: nowrap')
      expect(block).toContain('overflow: hidden')
      expect(block).toContain('text-overflow: ellipsis')
      expect(block).toContain('min-height: 1.4em')
    }
    expect(cssBlock('.book-grid')).toContain('minmax(0, 1fr)')
    expect(cssBlock('.book-card')).toContain('min-width: 0')
    expect(cssBlock('.book-cover')).toContain('position: relative')
    expect(cssBlock('.book-cover')).toContain('aspect-ratio: 3 / 4')
    expect(cssBlock('.cover-img')).toContain('object-fit: cover')
  })

  it('pins 44px tap targets for the header and delete controls', () => {
    expect(cssBlock('.menu-button')).toContain('min-width: 44px')
    expect(cssBlock('.menu-button')).toContain('min-height: 44px')
    expect(cssBlock('.import-button')).toContain('min-height: 44px')
    expect(cssBlock('.delete-button')).toContain('min-width: 44px')
    expect(cssBlock('.delete-button')).toContain('min-height: 44px')
  })

  it('shows the import button only for admins', async () => {
    const adminWrapper = await mountLibrary(admin, [])
    const adminButton = adminWrapper.find('.import-button')
    expect(adminButton.exists()).toBe(true)
    expect(adminButton.text()).toContain('导入')
    adminWrapper.unmount()

    const readerWrapper = await mountLibrary(reader, [])
    expect(readerWrapper.find('.import-button').exists()).toBe(false)
    expect(readerWrapper.find('input[type="file"]').exists()).toBe(false)
    readerWrapper.unmount()
  })

  it('shows the delete button only for admins', async () => {
    const adminWrapper = await mountLibrary(admin, [makeBook()])
    const adminButton = adminWrapper.find('.delete-button')
    expect(adminButton.exists()).toBe(true)
    expect(adminButton.text()).toBe('删除')
    adminWrapper.unmount()

    const readerWrapper = await mountLibrary(reader, [makeBook()])
    expect(readerWrapper.find('.delete-button').exists()).toBe(false)
    readerWrapper.unmount()
  })

  it('links the cover and title to the reader and keeps deletion outside the link', async () => {
    const wrapper = await mountLibrary(admin, [makeBook({ id: 7 })])
    const link = wrapper.get('.book-link')
    expect(link.attributes('href')).toBe('/book/7')
    expect(link.find('.book-cover').exists()).toBe(true)
    expect(link.find('.book-title').exists()).toBe(true)
    expect(link.find('.delete-button').exists()).toBe(false)
    expect(wrapper.find('.delete-button').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows a placeholder when the book has no cover', async () => {
    const wrapper = await mountLibrary(reader, [makeBook({ title: 'Dune', has_cover: false })])

    expect(wrapper.find('img').exists()).toBe(false)
    const placeholder = wrapper.find('.cover-placeholder')
    expect(placeholder.exists()).toBe(true)
    expect(placeholder.text()).toBe('D')
    wrapper.unmount()
  })

  it('falls back to the placeholder when the cover image fails to load', async () => {
    const wrapper = await mountLibrary(reader, [makeBook({ id: 7, title: 'Fallback', has_cover: true })])

    const img = wrapper.find('img')
    expect(img.exists()).toBe(true)
    expect(img.attributes('src')).toBe('/api/books/7/cover')

    await img.trigger('error')

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('.cover-placeholder').text()).toBe('F')
    wrapper.unmount()
  })

  it('renders the progress label for zero, partial and full', async () => {
    const wrapper = await mountLibrary(reader, [
      makeBook({ id: 1, percent: 0 }),
      makeBook({ id: 2, percent: 50 }),
      makeBook({ id: 3, percent: 100 }),
    ])

    const labels = wrapper.findAll('.progress-label').map((el) => el.text())
    expect(labels).toEqual(['还没开始', '已读 50%', '已读 100%'])
    wrapper.unmount()
  })

  it('rounds progress before choosing the label so seams stay consistent', async () => {
    const wrapper = await mountLibrary(reader, [
      makeBook({ id: 1, percent: 0.4 }),
      makeBook({ id: 2, percent: 99.6 }),
    ])

    const labels = wrapper.findAll('.progress-label').map((el) => el.text())
    expect(labels).toEqual(['还没开始', '已读 100%'])
    wrapper.unmount()
  })

  it('keeps title and author lines rendered when they are empty', async () => {
    const wrapper = await mountLibrary(reader, [makeBook({ title: '', author: '', has_cover: false })])

    const title = wrapper.find('.book-title')
    expect(title.exists()).toBe(true)
    expect(title.text()).toBe('')

    const author = wrapper.find('.book-author')
    expect(author.exists()).toBe(true)
    expect(author.text()).toBe('佚名')
    expect(author.attributes('title')).toBe('佚名')
    expect(wrapper.find('.cover-placeholder').text()).toBe('?')
    wrapper.unmount()
  })

  it('deletes a book after confirmation and reloads the library', async () => {
    const book = makeBook({ id: 9, title: 'Mis-imported' })
    vi.mocked(api.books).mockResolvedValueOnce([book]).mockResolvedValueOnce([])
    const deleteBook = vi.spyOn(api, 'deleteBook').mockResolvedValue({ ok: true })
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    const wrapper = await mountView(admin)

    await wrapper.find('.delete-button').trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalledWith(
      '删除《Mis-imported》？\n这会移除导入的 epub 和所有读者的阅读进度，且无法恢复。',
    )
    expect(deleteBook).toHaveBeenCalledWith(9)
    expect(api.books).toHaveBeenCalledTimes(2)
    expect(wrapper.findAll('.book-card')).toHaveLength(0)
    wrapper.unmount()
  })

  it('ignores a second delete click while the first deletion is in flight', async () => {
    const book = makeBook({ id: 5 })
    vi.mocked(api.books).mockResolvedValueOnce([book]).mockResolvedValueOnce([])
    let resolveDelete!: (value: { ok: boolean }) => void
    const deleteBook = vi.spyOn(api, 'deleteBook').mockImplementation(
      () => new Promise((resolve) => { resolveDelete = resolve }),
    )
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    const wrapper = await mountView(admin)

    const button = wrapper.find('.delete-button')
    await button.trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalledTimes(1)
    expect(button.attributes('disabled')).toBeDefined()
    expect(button.text()).toBe('删除中…')

    await button.trigger('click')
    await flushPromises()
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(deleteBook).toHaveBeenCalledTimes(1)

    resolveDelete({ ok: true })
    await flushPromises()
    expect(wrapper.findAll('.book-card')).toHaveLength(0)
    wrapper.unmount()
  })

  it('does not delete when confirmation is cancelled and stops the click from bubbling', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const deleteBook = vi.spyOn(api, 'deleteBook').mockResolvedValue({ ok: true })
    const wrapper = await mountLibrary(admin, [makeBook({ id: 4 })])
    const outerClick = vi.fn()
    wrapper.element.addEventListener('click', outerClick)

    await wrapper.find('.delete-button').trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalledTimes(1)
    expect(deleteBook).not.toHaveBeenCalled()
    expect(wrapper.findAll('.book-card')).toHaveLength(1)
    expect(outerClick).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('disables the import button while an upload is in flight', async () => {
    let resolveImport!: (value: { id: number }) => void
    const importBook = vi.spyOn(api, 'importBook').mockImplementation(
      () => new Promise((resolve) => { resolveImport = resolve }),
    )
    const wrapper = await mountLibrary(admin, [])
    const input = wrapper.find('input[type="file"]')
    const file = new File(['epub'], 'book.epub', { type: 'application/epub+zip' })
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })

    await input.trigger('change')
    await flushPromises()

    const button = wrapper.find('.import-button')
    expect(importBook).toHaveBeenCalledWith(file)
    expect(button.attributes('disabled')).toBeDefined()
    expect(button.text()).toBe('导入中…')

    resolveImport({ id: 1 })
    await flushPromises()
    expect(button.attributes('disabled')).toBeUndefined()
    expect(button.text()).toContain('导入 epub')
    wrapper.unmount()
  })

  it('shows the loading state while the library is loading', async () => {
    let resolveBooks!: (books: BookMeta[]) => void
    vi.mocked(api.books).mockImplementation(
      () => new Promise<BookMeta[]>((resolve) => { resolveBooks = resolve }),
    )
    const wrapper = await mountView(reader)

    expect(wrapper.text()).toContain('加载中…')

    resolveBooks([])
    await flushPromises()
    expect(wrapper.text()).toContain('书库还是空的')
    wrapper.unmount()
  })

  it('shows the empty state when there are no books', async () => {
    const wrapper = await mountLibrary(reader, [])
    expect(wrapper.text()).toContain('书库还是空的')
    wrapper.unmount()
  })

  it('shows the error message when loading the library fails', async () => {
    vi.mocked(api.books).mockRejectedValue(new ApiError(500, 'load failed'))
    const wrapper = await mountView(reader)

    expect(wrapper.find('[role="alert"]').text()).toBe('load failed')
    wrapper.unmount()
  })

  it('registers the bookshelf at the root route', () => {
    expect(appRouter.resolve('/').name).toBe('library')
  })
})
