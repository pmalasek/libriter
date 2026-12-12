import { Dimensions, Platform, useWindowDimensions } from 'react-native'
import { useSafeAreaInsets, type EdgeInsets } from 'react-native-safe-area-context'
import type { PlaybackClient } from 'sceniter-shared'

/**
 * Na čem aplikace běží. Android má jeden build pro televizi i telefon
 * (manifest má LAUNCHER i LEANBACK_LAUNCHER), proto se rozhoduje za běhu,
 * ne podle EXPO_TV při sestavení.
 */
export const isTV = Platform.isTV

/** Na čem se přehrává – pro statistiky přehrávání na serveru. */
export const playbackClient: PlaybackClient =
  Platform.OS === 'ios' ? (isTV ? 'apple_tv' : 'ios') : isTV ? 'google_tv' : 'android'

/** Telefon nebo tablet – ovládá se dotykem. */
export const isHandheld = !isTV

/**
 * Tablet: kratší strana obrazovky aspoň 600 dp (hranice Material i iPad mini).
 * Bere se fyzická obrazovka, ne okno – rozdělená obrazovka z tabletu telefon nedělá.
 */
const screen = Dimensions.get('screen')
export const isTablet = isHandheld && Math.min(screen.width, screen.height) >= 600

export interface Layout {
  width: number
  height: number
  portrait: boolean
  /** Okraje kolem výřezu a home indikátoru; na TV nuly. */
  insets: EdgeInsets
}

const NO_INSETS: EdgeInsets = { top: 0, right: 0, bottom: 0, left: 0 }

/**
 * Rozměry okna, které se mění s otočením. Na TV se okno nemění a insets
 * nejsou – hook tam vrací totéž co dřív Dimensions při startu.
 */
export function useLayout(): Layout {
  const { width, height } = useWindowDimensions()
  // Na televizi SafeAreaProvider není (viz app/_layout.tsx) a hook by bez něj
  // spadl. isTV se za běhu nemění, takže pořadí hooků zůstává stálé.
  const insets = isTV ? NO_INSETS : useSafeAreaInsets() // eslint-disable-line react-hooks/rules-of-hooks
  return { width, height, portrait: height > width, insets }
}

/**
 * Kolik sloupců karet dané šířky (v bodech) se vejde do okna. Pro mřížky,
 * které se na telefonu přepočítávají po otočení.
 */
export function columnsFor(available: number, itemWidth: number, gap: number, min = 1): number {
  return Math.max(min, Math.floor((available + gap) / (itemWidth + gap)))
}
