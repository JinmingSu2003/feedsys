import { defineConfig } from 'vite'
import { fileURLToPath } from 'node:url'

const backend = process.env.VIDEO_FEED_BACKEND || 'http://127.0.0.1:9090'

export default defineConfig({
  server: {
    fs: { allow: [fileURLToPath(new URL('..', import.meta.url))] },
    proxy: Object.fromEntries(['/account', '/feed', '/follow', '/video', '/comment', '/agent', '/notification', '/history', '/static', '/ui-assets']
      .map((path) => [path, backend])),
  },
  build: {
    outDir: '../backend/web/react',
    emptyOutDir: true,
    assetsDir: 'ui',
  },
  esbuild: { jsx: 'automatic' },
})
