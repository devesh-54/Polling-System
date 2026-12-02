import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  if (mode === 'production') {
    const apiUrl = env.VITE_API_URL || process.env.VITE_API_URL
    const wsUrl = env.VITE_WS_URL || process.env.VITE_WS_URL
    if (!apiUrl || !wsUrl) {
      throw new Error(
        'Production build failed: VITE_API_URL and VITE_WS_URL must be set (e.g., https://... and wss://...).',
      )
    }
  }

  return {
    plugins: [react()],
    server: {
      port: 5173,
    },
  }
})
