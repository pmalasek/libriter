import type { PlaybackClient } from 'sceniter-shared'

/**
 * Profil přehrávání pro server: Safari (macOS, iOS) má nativní HLS a umí
 * HEVC i AC3, ostatní prohlížeče přehrávají HLS přes hls.js (MSE).
 */
export type PlaybackProfile = 'web' | 'safari'

export function detectProfile(): PlaybackProfile {
  const ua = navigator.userAgent
  const safari = /^((?!chrome|chromium|android|crios|fxios|edg).)*safari/i.test(ua)
  return safari ? 'safari' : 'web'
}

/**
 * Prohlížeč pro statistiky přehrávání a jeho hlavní verze. Na server jde
 * jen tohle, nikdy celý User-Agent.
 */
export function detectClient(ua = navigator.userAgent): { client: PlaybackClient; version?: string } {
  const pick = (client: PlaybackClient, re: RegExp) => ({ client, version: re.exec(ua)?.[1] })
  if (/edg(e|a|ios)?\//i.test(ua)) return pick('web_edge', /edg(?:e|a|ios)?\/(\d+)/i)
  if (/firefox\/|fxios\//i.test(ua)) return pick('web_firefox', /(?:firefox|fxios)\/(\d+)/i)
  if (/opr\/|opera/i.test(ua)) return { client: 'web_other' }
  if (/chrome\/|crios\//i.test(ua)) return pick('web_chrome', /(?:chrome|crios)\/(\d+)/i)
  if (/safari/i.test(ua)) return pick('web_safari', /version\/(\d+)/i)
  return { client: 'web_other' }
}

/** Přehraje prohlížeč HLS sám (bez hls.js)? */
export function hasNativeHls(video: HTMLVideoElement): boolean {
  return video.canPlayType('application/vnd.apple.mpegurl') !== ''
}

const DEVICE_KEY = 'sceniter.device'
const AUDIO_LANGUAGE_KEY = 'sceniter.audioLanguage'

/**
 * Preferovaný jazyk zvuku: jazyk stopy, kterou divák naposledy vybral ručně.
 * Server podle něj vybírá stopu u dalších titulů; undefined = jazyk výchozí stopy.
 */
export function audioLanguage(): string | undefined {
  try {
    return localStorage.getItem(AUDIO_LANGUAGE_KEY) ?? undefined
  } catch {
    return undefined
  }
}

export function rememberAudioLanguage(lang: string | undefined) {
  try {
    if (lang) localStorage.setItem(AUDIO_LANGUAGE_KEY, lang)
  } catch {
    // private mode – volba platí jen pro tento titul
  }
}

/** Trvalé ID prohlížeče pro zápis pozice (rozlišení zařízení na serveru). */
export function deviceId(): string {
  try {
    let id = localStorage.getItem(DEVICE_KEY)
    if (!id) {
      id = crypto.randomUUID()
      localStorage.setItem(DEVICE_KEY, id)
    }
    return id
  } catch {
    return 'web'
  }
}
