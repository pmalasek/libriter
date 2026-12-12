import i18next, { type BackendModule, type TFunction } from 'i18next'

import en from './locales/en'

/**
 * Lokalizace sdílená všemi aplikacemi. Balíček drží jedinou instanci
 * i18next – používají ji formátovací funkce i React vrstvy aplikací
 * (react-i18next dostane tuto instanci přes I18nextProvider).
 *
 * Výchozí angličtina je v základním balíčku hned (slouží i jako fallback),
 * ostatní jazyky se načítají dynamicky přes `import()` až při prvním použití,
 * takže prohlížeč nestahuje překlady pro jazyky, které uživatel nepoužívá.
 */

export const UI_LANGUAGES = ['en', 'cs', 'fr', 'de', 'es'] as const
export type UILanguage = (typeof UI_LANGUAGES)[number]

export const DEFAULT_UI_LANGUAGE: UILanguage = 'en'

export type LazyUILanguage = Exclude<UILanguage, typeof DEFAULT_UI_LANGUAGE>
export type LocaleLoader = () => Promise<{ default: object }>

/** Názvy jazyků v nich samotných – pro výběr jazyka rozhraní. */
export const UI_LANGUAGE_NAMES: Record<UILanguage, string> = {
  en: 'English',
  cs: 'Čeština',
  fr: 'Français',
  de: 'Deutsch',
  es: 'Español',
}

export function isUILanguage(value: unknown): value is UILanguage {
  return typeof value === 'string' && (UI_LANGUAGES as readonly string[]).includes(value)
}

/**
 * Podporovaný jazyk z libovolné značky („cs-CZ“, „de_AT“, „EN“). Když žádná
 * ze značek podporovaná není, vrací undefined – o výchozím jazyce rozhoduje
 * volající.
 */
export function matchUILanguage(
  ...tags: (string | null | undefined)[]
): UILanguage | undefined {
  for (const tag of tags) {
    const base = tag?.trim().toLowerCase().split(/[-_]/)[0]
    if (isUILanguage(base)) return base
  }
  return undefined
}

/**
 * Jazyk rozhraní podle priority: profil uživatele → uložená volba zařízení →
 * jazyky systému/prohlížeče → angličtina.
 */
export function resolveUILanguage(
  profile: string | null | undefined,
  stored: string | null | undefined,
  system: readonly string[],
): UILanguage {
  return matchUILanguage(profile, stored) ?? matchUILanguage(...system) ?? DEFAULT_UI_LANGUAGE
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function deepMerge(target: Record<string, unknown>, source: Record<string, unknown>): Record<string, unknown> {
  for (const [key, val] of Object.entries(source)) {
    if (isPlainObject(val) && isPlainObject(target[key])) {
      deepMerge(target[key], val)
    } else {
      target[key] = isPlainObject(val) ? deepMerge({}, val) : val
    }
  }
  return target
}

const loaders: Record<LazyUILanguage, LocaleLoader[]> = {
  cs: [() => import('./locales/cs')],
  fr: [() => import('./locales/fr')],
  de: [() => import('./locales/de')],
  es: [() => import('./locales/es')],
}

const loading = new Map<UILanguage, Promise<Record<string, unknown>>>()

function loadMergedCatalog(lang: LazyUILanguage): Promise<Record<string, unknown>> {
  const existing = loading.get(lang)
  if (existing) return existing
  const promise = Promise.all(loaders[lang].map((load) => load()))
    .then((mods) => {
      const merged: Record<string, unknown> = {}
      for (const mod of mods) {
        deepMerge(merged, mod.default as Record<string, unknown>)
      }
      return merged
    })
    .catch((err) => {
      loading.delete(lang)
      throw err
    })
  loading.set(lang, promise)
  return promise
}

const localeBackend: BackendModule = {
  type: 'backend',
  init() {},
  read(language, namespace, callback) {
    if (namespace !== 'translation' || !isUILanguage(language) || language === DEFAULT_UI_LANGUAGE) {
      callback(null, {})
      return
    }
    loadMergedCatalog(language)
      .then((merged) => callback(null, merged))
      .catch((err: unknown) => callback(err instanceof Error ? err : new Error(String(err)), null))
  },
}

export const i18n = i18next.createInstance()

void i18n.use(localeBackend).init({
  lng: DEFAULT_UI_LANGUAGE,
  fallbackLng: DEFAULT_UI_LANGUAGE,
  supportedLngs: UI_LANGUAGES,
  partialBundledLanguages: true,
  // Kopie: addResourceBundle při slučování textů produktu mění objekty
  // v instanci; výchozí `en` je k dispozici synchronně hned pro první render.
  resources: {
    en: { translation: deepMerge({}, en as Record<string, unknown>) },
  },
  // Výchozí jazyk je už v balíčku, takže inicializace doběhne synchronně.
  initAsync: false,
  // React escapuje sám.
  interpolation: { escapeValue: false },
  returnNull: false,
})

/**
 * Překlad mimo React (formátovací funkce, chyby API). Obal místo `bind`,
 * který by ztratil přetížení a typy klíčů. Vždy překládá aktuálním jazykem.
 */
export const t = ((...args: Parameters<TFunction>) => i18n.t(...args)) as unknown as TFunction

/** Aktuální jazyk rozhraní, zároveň značka pro Intl formattery. */
export function currentLanguage(): UILanguage {
  return matchUILanguage(i18n.language) ?? DEFAULT_UI_LANGUAGE
}

/** Katalog jádra – produkty z něj skládají typ svého celého katalogu. */
export type CoreCatalog = typeof en

/**
 * Přidá texty produktu do sdílené instance synchronně (pro všechny jazyky).
 * Pro menší webový bundle preferujte `registerTranslationLoaders`.
 */
export function registerTranslations(catalogs: Record<UILanguage, object>) {
  for (const lang of UI_LANGUAGES) {
    i18n.addResourceBundle(lang, 'translation', catalogs[lang], true, true)
  }
}

/**
 * Zaregistruje texty produktu: výchozí angličtina se sloučí hned synchronně,
 * ostatní jazyky se načtou dynamicky až ve chvíli, kdy se přepne jazyk.
 */
export function registerTranslationLoaders(
  enCatalog: object,
  asyncLoaders: Record<LazyUILanguage, LocaleLoader>,
) {
  i18n.addResourceBundle(DEFAULT_UI_LANGUAGE, 'translation', enCatalog, true, true)
  for (const [lang, load] of Object.entries(asyncLoaders) as [LazyUILanguage, LocaleLoader][]) {
    loaders[lang].push(load)
    // Pokud byl jazyk už dříve načtený, doplníme do něj i nově zaregistrovaný katalog.
    if (i18n.hasResourceBundle(lang, 'translation')) {
      void load().then((mod) => i18n.addResourceBundle(lang, 'translation', mod.default, true, true))
    }
  }
}
