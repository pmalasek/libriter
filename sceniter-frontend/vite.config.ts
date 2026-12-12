import { writeFileSync } from 'node:fs'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'

// Frontend se sestavuje přímo do backendu, odkud se přes go:embed
// vkompiluje do binárky (server/internal/sceniter/web).
const outDir = path.resolve(import.meta.dirname, '../server/internal/sceniter/web/dist')

const backendUrl = process.env.BACKEND_URL ?? 'http://localhost:8080'

// emptyOutDir smaže i .gitkeep, který drží adresář v gitu; po buildu ho vrátíme.
function keepGitkeep(): Plugin {
  return {
    name: 'sceniter-keep-gitkeep',
    apply: 'build',
    closeBundle() {
      writeFileSync(path.join(outDir, '.gitkeep'), '')
    },
  }
}

export default defineConfig({
  plugins: [react(), tailwindcss(), keepGitkeep()],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, 'src'),
    },
  },
  server: {
    host: true,
    // Libriter běží na 5173; oba weby jdou proti stejnému backendu.
    port: 5174,
    allowedHosts: true,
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
