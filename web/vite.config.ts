import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'
import { VitePWA } from 'vite-plugin-pwa'

const server = process.env.COMBNOTE_URL ?? 'http://localhost:8080' // started by "make dev"

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: 'prompt', // never reload while somebody fills in a form
      injectRegister: false,
      manifest: {
        id: '/',
        name: 'CombNote',
        short_name: 'CombNote',
        description: 'Records for apiaries and hives',
        start_url: '/',
        display: 'standalone',
        background_color: '#eef2ee',
        theme_color: '#1f4d3a',
        icons: [
          { src: '/icon-192.png', sizes: '192x192', type: 'image/png' },
          { src: '/icon-512.png', sizes: '512x512', type: 'image/png' },
          { src: '/icon-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        globPatterns: ['**/*.{js,css,html,svg,png}'],
        navigateFallback: '/index.html',
        // These belong to the server, not to the app.
        navigateFallbackDenylist: [/^\/api\//, /^\/auth\//, /^\/mcp$/, /^\/healthz$/, /^\/readyz$/],
      },
    }),
  ],
  // The service worker loads everything at once anyway, so splitting has no advantage.
  build: { chunkSizeWarningLimit: 800 },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      // The server only accepts changes from its own origin.
      '/api': { target: server, headers: { origin: server } },
      '/auth': { target: server, headers: { origin: server } },
    },
  },
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
})
