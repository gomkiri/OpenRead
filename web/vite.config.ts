import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => ({
  plugins: [vue(), {
    name: 'android-entry',
    transformIndexHtml: {
      order: 'pre',
      handler: (html) => mode === 'android' ? html.replace('/src/main.ts', '/src/android.ts') : html,
    },
  }],
  build: { outDir: mode === 'android' ? 'dist-android' : 'dist', emptyOutDir: true },
  server: {
    proxy: { '/api': 'http://127.0.0.1:8080' },
  },
}))
