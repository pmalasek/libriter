import { writeFileSync } from 'node:fs'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'

// Frontend se sestavuje přímo do backendu, odkud se přes go:embed
// vkompiluje do binárky – žádný kopírovací krok není potřeba.
const outDir = path.resolve(import.meta.dirname, '../server/internal/libriter/web/dist')

const backendUrl = process.env.BACKEND_URL ?? 'http://localhost:8080'

// emptyOutDir smaže i .gitkeep, který drží adresář v gitu a zajišťuje,
// že `go build` projde i bez sestaveného frontendu. Po buildu ho vrátíme.
function keepGitkeep(): Plugin {
  return {
    name: 'libriter-keep-gitkeep',
    apply: 'build',
    closeBundle() {
      writeFileSync(path.join(outDir, '.gitkeep'), '')
    },
  }
}

// Node (a tím i dev server Vite) shodí požadavek, který nedorazí celý do
// 5 minut (requestTimeout 300 s). Import knih nahrává soubory po gigabajtech
// a přes síť to trvá déle – upload by skončil chybou těsně před koncem.
// Produkční nginx má pro upload vlastní limity, tady limit prostě vypneme.
function noRequestTimeout(): Plugin {
  return {
    name: 'libriter-no-request-timeout',
    apply: 'serve',
    configureServer(server) {
      if (server.httpServer && 'requestTimeout' in server.httpServer) {
        server.httpServer.requestTimeout = 0
      }
    },
  }
}

export default defineConfig({
  plugins: [react(), tailwindcss(), keepGitkeep(), noRequestTimeout()],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, 'src'),
    },
  },
  server: {
    // Naslouchat na všech rozhraních (0.0.0.0), aby šel dev server otevřít
    // i z jiného počítače, ne jen z localhostu.
    host: true,
    port: 5173,
    // Povolit i přístup přes hostname, ne jen IP adresu.
    allowedHosts: true,
    // Backend běží samostatně (výchozí :8080); proxy nás zbavuje potřeby CORS
    // a frontend tak volá stejné relativní cesty jako v produkci.
    // Jiný port backendu: BACKEND_URL=http://localhost:9000 npm run dev
    proxy: {
      '/api': backendUrl,
      '/health': backendUrl,
    },
  },
  build: {
    outDir,
    emptyOutDir: true,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            // Sloučí jádro i produkt pro každý dynamicky načítaný jazyk do jednoho chunku.
            {
              debugName: 'locale',
              name(id) {
                const m = /\/i18n\/locales\/(cs|de|es|fr)(?:\/|\.ts$)/.exec(id)
                return m ? `locale-${m[1]}` : null
              },
              priority: 40,
            },
            {
              name: 'vendor-react',
              test: /\/node_modules\/(react|react-dom|scheduler|react-router)\//,
              priority: 30,
            },
            {
              name: 'vendor-ui',
              test: /\/node_modules\/(radix-ui|@radix-ui|@floating-ui|sonner|react-remove-scroll|react-remove-scroll-bar|react-style-singleton|aria-hidden|use-callback-ref|use-sidecar)\//,
              priority: 20,
            },
            {
              name: 'vendor-query',
              test: /\/node_modules\/@tanstack\//,
              priority: 20,
            },
            {
              name: 'vendor-i18n',
              test: /\/node_modules\/(i18next|react-i18next)\//,
              priority: 20,
            },
          ],
        },
      },
    },
  },
})
