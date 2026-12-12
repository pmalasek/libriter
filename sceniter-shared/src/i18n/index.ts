import { registerTranslationLoaders, type CoreCatalog } from 'core-shared'

import en from './locales/en'

// Texty Sceniteru (a přepsané texty jádra – název aplikace, úvod
// přihlášení) se přidají do sdílené instance: `en` hned, ostatní jazyky
// dynamicky při prvním použití.
registerTranslationLoaders(en, {
  cs: () => import('./locales/cs'),
  fr: () => import('./locales/fr'),
  de: () => import('./locales/de'),
  es: () => import('./locales/es'),
})

declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: CoreCatalog & typeof en }
  }
}
