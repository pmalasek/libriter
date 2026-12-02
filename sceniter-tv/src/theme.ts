import { Dimensions, Platform } from 'react-native'
import { lchHex, lchRgba, oklch, oklchToRgb, THEMES } from 'sceniter-shared'
import { isTablet, isTV } from './lib/device'
import { readThemeSync } from './lib/theme'

/**
 * Rozměry se navrhují pro plochu 1920 bodů na šířku (tvOS v 1080p).
 *
 * Televize je přepočítává na skutečnou šířku okna – Android TV má typicky
 * 960 dp. Telefon a tablet mají pevný poměr nezávislý na šířce: okno se
 * s otočením mění, ale StyleSheet.create po celé aplikaci se počítá jen
 * jednou při načtení. Text z návrhu (30) tak má na telefonu 16,5 pt.
 */
const BASE_WIDTH = 1920
const scale = isTV ? Dimensions.get('window').width / BASE_WIDTH : isTablet ? 0.65 : 0.55

/** Rozměr z návrhu (1920 px) na body/dp aktuální obrazovky. */
export function px(n: number): number {
  return Math.round(n * scale)
}

/**
 * Paleta z barevného tématu (core-shared/src/themes.ts) – televize je vždy
 * tmavá. Téma se čte jednou při startu: barvy jsou ve StyleSheet.create
 * po celé aplikaci, proto změna tématu v Nastavení aplikaci znovu načte.
 *
 * Kov tématu (měď, zlato) je akcent, brand barva tématu jen záře v pozadí;
 * fokus zůstává bílý – na televizi musí být vidět na první pohled.
 */
export const colorScheme = readThemeSync()
const t = THEMES[colorScheme].dark
const [bgR, bgG, bgB] = oklchToRgb(...t.background)
const [fgR, fgG, fgB] = oklchToRgb(...t.foreground)
const [ml, mc, mh] = t.metal

export const colors = {
  bg: lchHex(t.background),
  surface: lchHex(t.card),
  surfaceHi: lchHex(t.secondary),
  /** Neprůhledný panel nad videem (nabídka dalšího dílu). */
  panel: lchRgba(t.card, 0.94),
  brand: lchHex(t.brand),
  brandDeep: lchHex(t.brandDeep),
  text: lchHex(t.foreground),
  textDim: `rgba(${fgR},${fgG},${fgB},0.68)`,
  textFaint: `rgba(${fgR},${fgG},${fgB},0.44)`,
  accent: lchHex(t.metal),
  accentDeep: oklch(ml - 0.2, mc, mh),
  /** Světlý odlesk kovu (přechod ve značce). */
  accentLight: oklch(Math.min(ml + 0.1, 0.95), mc * 0.7, mh),
  /** Halo kolem zaměřené karty, vybrané pozadí. */
  accentSoft: lchRgba(t.metal, 0.2),
  focus: '#FFFFFF',
  onFocus: lchHex(t.background),
  danger: '#FF6B6B',
  scrim: `rgba(${bgR},${bgG},${bgB},0.92)`,
  /** Jemná světlá hrana karet a panelů, ať se neslévají s pozadím. */
  edge: 'rgba(255,255,255,0.08)',
  /** Skvrny záře v pozadí (Glow): brand a kov tématu – krytí určuje Glow. */
  glowCool: lchHex(t.brand),
  glowWarm: lchHex(t.metal),
  /** Kresba vlnitých linek v pozadí (Glow): světlý highlight a kov – krytí určuje Glow. */
  linesCool: lchHex(t.highlight),
  linesWarm: lchHex(t.metal),
}

/** Barva pozadí s průhledností – přechody nad obrázky a menu. */
export const bgAlpha = (a: number) => `rgba(${bgR},${bgG},${bgB},${a})`

/**
 * Paleta telefonu: stejné tokeny a odvozené barvy (sklo, hrany, záře) jako
 * mobilní Libriter (libriter-mobile/src/theme/palette.ts) v tmavém režimu –
 * obě aplikace pak vypadají jako jedna rodina. Video zůstává na tmavé.
 */
export const ph = {
  background: lchHex(t.background),
  foreground: lchHex(t.foreground),
  card: lchHex(t.card),
  primary: lchHex(t.primary),
  primaryForeground: lchHex(t.primaryForeground),
  secondary: lchHex(t.secondary),
  secondaryForeground: lchHex(t.secondaryForeground),
  muted: lchHex(t.secondary),
  mutedForeground: lchHex(t.mutedForeground),
  accent: lchHex(t.accent),
  highlight: lchHex(t.highlight),
  highlightForeground: lchHex(t.highlightForeground),
  destructive: lchHex(t.destructive),
  border: lchRgba(t.border, 0.12),
  glass: lchRgba(t.card, 0.5),
  glassStrong: lchRgba(t.sidebar, 0.72),
  /** Lišta tabů: bez rozostření (Android ho nemá) neprůhledná – text pod ní by rušil. */
  glassBar: lchHex(t.sidebar),
  glassEdge: lchRgba(t.border, 0.14),
  /** Záře pod hlavičkami: barva a krytí ve středu (do kraje mizí – GlassCard). */
  glow1: lchHex(t.brand),
  glow2: lchHex(t.metal),
  /** Primární barva s průhledností (aktivní tab, výběr). */
  primarySoft: lchRgba(t.primary, 0.12),
}

/** Zaoblení telefonu: 14 a jeho násobky jako v Libriteru. */
export const pr = { sm: 8.4, md: 11.2, lg: 14, xl: 19.6, '2xl': 28, '3xl': 36.4, '4xl': 44.8 } as const

/** Mezery telefonu (Libriter). */
export const sp = { xs: 4, sm: 8, md: 16, lg: 24, xl: 32 } as const

/** Výška spodní lišty tabů telefonu bez spodního bezpečného okraje. */
export const TAB_BAR_HEIGHT = 58

export const fonts = {
  heading: 'BricolageGrotesque_700Bold',
  headingMedium: 'BricolageGrotesque_600SemiBold',
  body: 'Geist_400Regular',
  bodyMedium: 'Geist_500Medium',
  bodyBold: 'Geist_600SemiBold',
}

// Velké nadpisy jsou na televizi pro pohled z gauče. Telefon má typografii
// mobilního Libriteru (Heading 30 / 26, SectionTitle 18, Body 15, Muted 13).
export const type = isTV
  ? {
      hero: { fontFamily: fonts.heading, fontSize: px(84), lineHeight: px(92), letterSpacing: -px(1.5) },
      title: { fontFamily: fonts.heading, fontSize: px(56), lineHeight: px(64), letterSpacing: -px(0.8) },
      section: { fontFamily: fonts.headingMedium, fontSize: px(34), lineHeight: px(42) },
      body: { fontFamily: fonts.body, fontSize: px(30), lineHeight: px(42) },
      bodyMedium: { fontFamily: fonts.bodyMedium, fontSize: px(30), lineHeight: px(40) },
      caption: { fontFamily: fonts.bodyMedium, fontSize: px(24), lineHeight: px(32) },
      small: { fontFamily: fonts.body, fontSize: px(22), lineHeight: px(30) },
    }
  : {
      hero: { fontFamily: fonts.headingMedium, fontSize: 26, lineHeight: 30, letterSpacing: -0.4 },
      title: { fontFamily: fonts.headingMedium, fontSize: 30, lineHeight: 34.5, letterSpacing: -0.4 },
      section: { fontFamily: fonts.headingMedium, fontSize: 18, lineHeight: 24, letterSpacing: -0.2 },
      body: { fontFamily: fonts.body, fontSize: 15, lineHeight: 21.75 },
      bodyMedium: { fontFamily: fonts.bodyMedium, fontSize: 15, lineHeight: 21.75 },
      caption: { fontFamily: fonts.bodyMedium, fontSize: 13, lineHeight: 18.85 },
      small: { fontFamily: fonts.body, fontSize: 12, lineHeight: 17.4 },
    }

/**
 * Okraje obsahu. Televize: overscan – 5 % šířky a výšky podle doporučení TV
 * platforem. Telefon: běžný okraj; výřez a home indikátor řeší insets
 * (useLayout v lib/device.ts) tam, kde obrazovka sahá ke kraji.
 */
export const safe = isTV ? { x: px(96), y: px(54) } : { x: isTablet ? 24 : 16, y: 12 }

export const radius = {
  card: px(18),
  button: px(14),
  pill: px(999),
}

/** Šířky karet (v px návrhu) – řady i mřížky drží pevné rozměry kvůli plynulosti. */
export const card = isTV ? {
  posterW: px(240),
  posterH: px(360),
  wideW: px(440),
  wideH: px(248),
  gap: px(32),
  focusScale: 1.08,
} : {
  // Telefon: police jako v Libriteru (128 bodů, mezera 16) – plakát je užší, ať se vejdou tři a kus.
  posterW: 116,
  posterH: 174,
  wideW: 248,
  wideH: 140,
  gap: 12,
  /** Zvětšení zaměřené karty; dotyk fokus nemá. */
  focusScale: 1,
}

export const isTVOS = Platform.OS === 'ios' && isTV
