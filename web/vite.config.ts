import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    port: 3857,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:3855',
        changeOrigin: true,
      },
      '/ws': {
        target: 'ws://127.0.0.1:3856',
        ws: true,
        changeOrigin: true,
      },
    },
  },
  preview: {
    port: 3857,
  },
})
