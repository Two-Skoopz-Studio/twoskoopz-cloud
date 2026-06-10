import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:3000',
        ws: true,
        timeout: 0, // disable proxy timeout for long-running SSE / VNC connections
      },
      '/health': 'http://localhost:3000',
    },
  },
})
