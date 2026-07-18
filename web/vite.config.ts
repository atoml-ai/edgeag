import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'

export default defineConfig(({ mode }) => ({
  plugins: [vue()],
  base: mode === 'development' ? '/' : '/static/',
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
    }
  },
  server: {
    host: '0.0.0.0',
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:20070',
        changeOrigin: true,
      },
      '/healthz': {
        target: 'http://127.0.0.1:20070',
        changeOrigin: true,
      },
    }
  },
  build: {
    outDir: 'static',
    emptyOutDir: true,
    assetsDir: 'assets',
  },
}))
