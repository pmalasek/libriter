import { Platform } from 'react-native'
import { getPlayback, type PlaybackMode } from 'sceniter-shared'
import { isTV } from '@/lib/device'
import type { Prefs } from '@/lib/storage'

/**
 * Profil klienta pro rozhodnutí o přehrávání. Platí i pro telefony: iPhone
 * má stejný AVPlayer jako Apple TV, telefon s Androidem stejný ExoPlayer jako
 * Google TV. Vlastní jméno by starší server neznal a dal by profil „web“
 * (bez HEVC a MKV), tedy zbytečný převod.
 */
export const PROFILE = Platform.OS === 'ios' ? 'tvos' : 'androidtv'

/**
 * Rozhodnutí o přehrávání – sdílené přehrávačem a přednačítáním z detailu.
 * Server při něm jen vybere režim a vydá token, převod nespouští, takže se
 * smí ptát dopředu. gcTime > 0, jinak by se přednačtená odpověď hned zahodila;
 * staleTime Infinity, aby běžící přehrávač nedostal pod rukama nový objekt.
 */
export function playbackQueryOptions(
  mediaId: string,
  prefs: Pick<Prefs, 'surround' | 'forceStereo' | 'audioLanguage'>,
  o: { audio?: number; mode?: PlaybackMode; attempt?: number } = {},
) {
  // Google TV propustí Dolby 5.1 jen na přání. Apple TV ho bere vždy, pokud
  // si divák nevynutil stereo; telefony (iPhone má profil Apple TV) stereo.
  const surround = Platform.OS === 'android' && isTV && prefs.surround
  const stereo = Platform.OS === 'ios' && (!isTV || prefs.forceStereo)
  const lang = prefs.audioLanguage
  return {
    queryKey: [
      'sceniter',
      'playback',
      mediaId,
      PROFILE,
      surround ? 1 : 0,
      stereo ? 1 : 0,
      lang ?? null,
      o.audio ?? null,
      o.mode ?? null,
      o.attempt ?? 0,
    ] as const,
    queryFn: () =>
      getPlayback(mediaId, {
        profile: PROFILE,
        audio: o.audio,
        mode: o.mode,
        surround: surround || undefined,
        stereo: stereo || undefined,
        lang,
      }),
    staleTime: Infinity,
    gcTime: 60_000,
    retry: false,
  }
}
