import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  base: '/app/animerss/',
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/app/animerss/api': {
        target: 'http://127.0.0.1:7799',
        changeOrigin: false,
      },
    },
  },
  build: {
    outDir: '../package/app/www',
    emptyOutDir: true,
  },
})
