import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { ApiError, api } from '../api/client'
import type { BookMeta } from '../api/types'
import { useLibraryStore } from './library'

const book: BookMeta = {
  id: 1,
  title: 'Book',
  author: 'Author',
  has_cover: true,
  chapter_idx: 0,
  sentence_idx: 0,
  percent: 0,
}

describe('useLibraryStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('load() populates books', async () => {
    vi.spyOn(api, 'books').mockResolvedValue([book])
    const store = useLibraryStore()

    await store.load()

    expect(store.books).toEqual([book])
    expect(store.loading).toBe(false)
    expect(store.error).toBeNull()
  })

  it('load() sets error and clears loading when the request fails', async () => {
    vi.spyOn(api, 'books').mockRejectedValue(new ApiError(500, 'load failed'))
    const store = useLibraryStore()

    await store.load()

    expect(store.error).toBe('load failed')
    expect(store.loading).toBe(false)
  })

  it('importBook() uploads the file and reloads the library', async () => {
    const upload = vi.spyOn(api, 'importBook').mockResolvedValue({ id: 2 })
    const list = vi.spyOn(api, 'books').mockResolvedValue([book])
    const store = useLibraryStore()
    const file = new File(['epub'], 'book.epub', { type: 'application/epub+zip' })

    await store.importBook(file)

    expect(upload).toHaveBeenCalledWith(file)
    expect(list).toHaveBeenCalledTimes(1)
    expect(store.books).toEqual([book])
    expect(store.error).toBeNull()
  })

  it('importBook() sets error and does not reload when the upload fails', async () => {
    vi.spyOn(api, 'importBook').mockRejectedValue(new ApiError(400, 'not an epub'))
    const list = vi.spyOn(api, 'books').mockResolvedValue([])
    const store = useLibraryStore()

    await store.importBook(new File(['x'], 'x.epub'))

    expect(store.error).toBe('not an epub')
    expect(list).not.toHaveBeenCalled()
  })

  it('remove() deletes the book and reloads the library', async () => {
    const del = vi.spyOn(api, 'deleteBook').mockResolvedValue({ ok: true })
    const list = vi.spyOn(api, 'books').mockResolvedValue([])
    const store = useLibraryStore()

    await store.remove(7)

    expect(del).toHaveBeenCalledWith(7)
    expect(list).toHaveBeenCalledTimes(1)
    expect(store.books).toEqual([])
    expect(store.error).toBeNull()
  })

  it('remove() sets error and does not reload when deletion fails', async () => {
    vi.spyOn(api, 'deleteBook').mockRejectedValue(new ApiError(403, 'forbidden'))
    const list = vi.spyOn(api, 'books').mockResolvedValue([book])
    const store = useLibraryStore()

    await store.remove(7)

    expect(store.error).toBe('forbidden')
    expect(list).not.toHaveBeenCalled()
  })
})
