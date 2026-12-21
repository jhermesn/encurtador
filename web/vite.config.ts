import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Inlined assets would need data: in the Content-Security-Policy.
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://localhost:8081' } },
})
