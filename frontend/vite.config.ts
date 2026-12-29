import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createWorkbenchManualChunks } from '@gewuyou/gkit-ui/vite'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const __dirname = path.dirname(fileURLToPath(import.meta.url))

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    manifest: true,
    rollupOptions: {
      output: {
        manualChunks: createWorkbenchManualChunks({
          includeOptionalVendors: ['tanstack', 'router', 'state'],
        }),
      },
    },
  },
  server: {
    port: 5174,
    proxy: {
      '/api': 'http://127.0.0.1:4173',
      '/mcp': 'http://127.0.0.1:4173',
    },
  },
})
