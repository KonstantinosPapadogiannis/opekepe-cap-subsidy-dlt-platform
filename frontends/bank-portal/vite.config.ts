import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// Dev-server proxy: the browser stays same-origin (localhost:517x) and Vite
// forwards /api → the local backend REST (:8090 by default), so there is NO CORS
// in dev — mirroring the nginx /api proxy used in production (see nginx.conf).
// Override the target per portal with VITE_DEV_PROXY when a backend listens
// elsewhere (e.g. VITE_DEV_PROXY=http://localhost:8091).
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': process.env.VITE_DEV_PROXY || 'http://localhost:8090',
    },
  },
})
