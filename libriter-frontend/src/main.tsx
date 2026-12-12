// libriter-shared jako první: zaregistruje jazykové katalogy Libriteru ještě
// před načtením počátečního jazyka.
import { i18n } from 'libriter-shared'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { ApiError } from '@/api/client'
import { AuthProvider } from '@/auth/AuthContext'
import { LanguageProvider } from '@/i18n/LanguageProvider'
import { Toaster } from '@/components/ui/sonner'
import { PlayerProvider } from '@/player/PlayerProvider'
import { ThemeProvider } from '@/theme/ThemeProvider'
import { BrandProvider } from 'core-web/src/brand'
import { readDeviceLanguage } from 'core-web/src/i18n/language'
import { App } from './App'
import { libriterBrand } from './brand'
import './index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      // 4xx jsou chyby klienta – opakování nemá smysl.
      retry: (failureCount, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
        return failureCount < 2
      },
    },
  },
})

const rootElement = document.getElementById('root')
if (!rootElement) throw new Error('Element #root nebyl nalezen')

const initialLang = readDeviceLanguage()
// Načteme aktivní jazyk ještě před prvním vykreslením (pro `en` nečeká na síť).
void (i18n.language === initialLang ? Promise.resolve() : i18n.changeLanguage(initialLang)).finally(() => {
  createRoot(rootElement).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <BrandProvider brand={libriterBrand}>
            <AuthProvider>
              <LanguageProvider>
                <ThemeProvider>
                  {/* Přehrávač stojí nad routerem, aby poslech přežil změnu stránky. */}
                  <PlayerProvider>
                    <App />
                    <Toaster />
                  </PlayerProvider>
                </ThemeProvider>
              </LanguageProvider>
            </AuthProvider>
          </BrandProvider>
        </BrowserRouter>
      </QueryClientProvider>
    </StrictMode>,
  )
})
