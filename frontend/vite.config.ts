import path from "path"
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv, type Connect, type Plugin } from 'vite'

// Payer pages (checkout, pay, QR, scan) are a separate, lighter entry: pay.html.
// Production rewrites live in vercel.json; this does the same for dev and preview.
const PAYER_PATH = /^\/(checkout|pay|qr|scan|qr-scan)(\/|$|\?)/

function payerEntry(): Plugin {
  const rewrite: Connect.NextHandleFunction = (req, _res, next) => {
    if (req.url && PAYER_PATH.test(req.url)) req.url = '/pay.html'
    next()
  }
  return {
    name: 'payer-entry',
    configureServer: (server) => void server.middlewares.use(rewrite),
    configurePreviewServer: (server) => void server.middlewares.use(rewrite),
  }
}

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiUrl = env.VITE_API_BASE_URL || process.env.VITE_API_BASE_URL || 'http://localhost:8080' 

  const apiProxy = { '/api': { target: apiUrl, changeOrigin: true } }

  return {
    plugins: [react(), payerEntry()],
    build: {
      rollupOptions: {
        input: { main: path.resolve(__dirname, 'index.html'), pay: path.resolve(__dirname, 'pay.html') },
      },
    },
    resolve: {
      alias: {
        "@": path.resolve(__dirname, "./src"),
      },
    },
    server: { proxy: apiProxy },
    // `vite preview` serves the production build (e.g. for Lighthouse) with the same API proxy.
    preview: { proxy: apiProxy },
  }
})
