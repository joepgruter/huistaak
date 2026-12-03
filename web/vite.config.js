import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  plugins: [svelte()],
  server: {
    proxy: {
      '/api': 'http://localhost:3552',
      '/healthz': 'http://localhost:3552'
    }
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true
  }
})
