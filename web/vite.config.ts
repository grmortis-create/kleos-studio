import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

const api = process.env.KLEOS_API ?? 'http://127.0.0.1:7654'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': { target: api, changeOrigin: false },
      '/media': { target: api, changeOrigin: false },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 1600,
    rollupOptions: {
      output: {
        manualChunks(id: string) {
          if (!id.includes('node_modules')) return undefined
          if (/[\/](recharts|d3-[a-z-]+|victory-vendor)[\/]/.test(id)) return 'charts'
          if (/[\/](react|react-dom|react-router|scheduler)[\/]/.test(id)) return 'react'
          if (id.includes('@radix-ui')) return 'radix'
          return undefined
        },
      },
    },
  },
})
