import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// Dev-server proxy: the browser stays same-origin (localhost:5174) and Vite
// forwards /api → the OPEKEPE backend REST (:8090 by default), so there is NO
// CORS in dev — mirroring the nginx /api proxy used in production (see
// nginx.conf). Override with VITE_DEV_PROXY when the backend listens elsewhere.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': process.env.VITE_DEV_PROXY || 'http://localhost:8090',
    },
  },
})
