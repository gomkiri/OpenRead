import { defineStore } from 'pinia'
import { api } from '../api/client'
import type { BookMeta } from '../api/types'

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

export const useLibraryStore = defineStore('library', {
  state: () => ({
    books: [] as BookMeta[],
    loading: false,
    error: null as string | null,
  }),
  actions: {
    async load() {
      this.loading = true
      this.error = null
      try {
        this.books = await api.books()
      } catch (err) {
        this.error = errorMessage(err)
      } finally {
        this.loading = false
      }
    },
    async importBook(file: File) {
      this.error = null
      try {
        await api.importBook(file)
      } catch (err) {
        this.error = errorMessage(err)
        return
      }
      await this.load()
    },
    async remove(id: number) {
      this.error = null
      try {
        await api.deleteBook(id)
      } catch (err) {
        this.error = errorMessage(err)
        return
      }
      await this.load()
    },
  },
})
