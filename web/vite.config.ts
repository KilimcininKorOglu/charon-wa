import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

const apiTarget = process.env.VITE_API_URL || 'http://localhost:2121'
const wsTarget = process.env.VITE_WS_URL || 'ws://localhost:2121'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // scripts/third-party-licenses.sh reads this list for the release archives.
  build: { license: { fileName: 'licenses.json' } },
  server: {
    port: 5173,
    proxy: {
      // The Messages page opens the WebSocket /api/listen/:instanceId.
      '/api': { target: apiTarget, ws: true },
      '/auth': apiTarget,
      '/mcp': apiTarget,
      '/uploads': apiTarget,
      '/ws': {
        target: wsTarget,
        ws: true,
      },
      '/logout': apiTarget,
      // /login, /register, /refresh are both SPA routes and API endpoints.
      // Only proxy non-GET requests (POST) to the API backend.
      '/login': {
        target: apiTarget,
        bypass: (req) => {
          if (req.method === 'GET') return req.url
        },
      },
      '/register': {
        target: apiTarget,
        bypass: (req) => {
          if (req.method === 'GET') return req.url
        },
      },
      '/refresh': {
        target: apiTarget,
        bypass: (req) => {
          if (req.method === 'GET') return req.url
        },
      },
    },
  },
})
