import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

// In development the Gateway (:8080) is the only backend: /rest for login, /api/v1/pulse for Pulse.
const gateway = process.env.GATEWAY_URL ?? 'http://localhost:8080'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/rest': gateway,
      '/api': { target: gateway, changeOrigin: false },
    },
  },
  test: { environment: 'jsdom' },
})
