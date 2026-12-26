import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { api } from '../api/client'
import type { BookMeta, User } from '../api/types'
import { router as appRouter } from '../router'
import { useAuthStore } from '../stores/auth'
import LibraryView from './LibraryView.vue'

const admin: User = { id: 1, username: 'admin', role: 'admin' }
const reader: User = { id: 2, username: 'reader', role: 'reader' }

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

async function mountLibrary(user: User, books: BookMeta[]): Promise<VueWrapper> {
  vi.mocked(api.books).mockResolvedValue(books)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuthStore(pinia).user = user
  const wrapper = mount(LibraryView, { global: { plugins: [pinia] } })
  await flushPromises()
  return wrapper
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

  it('registers the bookshelf at the root route', () => {
    expect(appRouter.resolve('/').name).toBe('library')
  })
})
