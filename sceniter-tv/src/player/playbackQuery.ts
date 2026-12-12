import { Platform } from 'react-native'
import { getPlayback, type PlaybackMode } from 'sceniter-shared'
import { isTV } from '@/lib/device'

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
  o: { audio?: number; mode?: PlaybackMode; attempt?: number; surround?: boolean } = {},
) {
  const surround = Platform.OS === 'android' && isTV && Boolean(o.surround)
  return {
    queryKey: ['sceniter', 'playback', mediaId, PROFILE, surround ? 1 : 0, o.audio ?? null, o.mode ?? null, o.attempt ?? 0] as const,
    queryFn: () => getPlayback(mediaId, { profile: PROFILE, audio: o.audio, mode: o.mode, surround: surround || undefined }),
    staleTime: Infinity,
    gcTime: 60_000,
    retry: false,
  }
}
