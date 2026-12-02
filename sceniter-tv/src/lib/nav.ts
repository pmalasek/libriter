import { useEffect, useRef } from 'react'
import { TVEventControl } from 'react-native'
import { router } from 'expo-router'
import { isTVOS } from '@/theme'

export interface PlayParams {
  mediaId: string
  movieId?: string
  episodeId?: string
  title: string
  subtitle?: string
  /** Pozice v sekundách z dat obrazovky, od které pokračovat; 0 = bez uložené pozice. */
  start?: number
  /**
   * Výslovně od začátku. Jinak si přehrávač před startem ověří pozici na
   * serveru – data obrazovky můžou být stará (díl rozkoukaný na jiné TV).
   */
  fromStart?: boolean
}

export const openMovie = (id: string) => router.push({ pathname: '/movie/[id]', params: { id } } as never)
export const openShow = (id: string) => router.push({ pathname: '/show/[id]', params: { id } } as never)
export const openPerson = (id: string) => router.push({ pathname: '/person/[id]', params: { id } } as never)

/**
 * Hledat z tlačítka v knihovně: sekce se přepínají `replace` jako z bočního
 * menu (Zpět pak vede do menu). `focus` dá fokus rovnou do pole s klávesnicí.
 */
export const openSearch = () => router.replace({ pathname: '/search', params: { focus: '1' } } as never)

/**
 * Z přehrávače na detail seriálu se zaměřeným dílem. Když přehrávač leží
 * přímo nad detailem toho seriálu (přišlo se z něj), stačí krok zpět a nové
 * params – přehrávač se odmontuje a video se zastaví. Jinak přehrávač nahradí
 * (Zpět pak vede tam, odkud se přehrávalo – třeba na Domů).
 *
 * `router.dismissTo` se nehodí: cestu porovnává i s params, takže detail
 * s jinými params nenajde a otevřel by druhý nad přehrávačem.
 */
export function goToShowEpisode(e: { show_id: string; id: string; season: number }, belowPlayer: boolean) {
  const params = { episode: e.id, season: String(e.season) }
  if (belowPlayer) {
    router.back()
    router.setParams(params as never)
  } else router.replace({ pathname: '/show/[id]', params: { id: e.show_id, ...params } } as never)
}

export function play(p: PlayParams) {
  const params: Record<string, string> = { mediaId: p.mediaId, title: p.title }
  if (p.movieId) params.movieId = p.movieId
  if (p.episodeId) params.episodeId = p.episodeId
  if (p.subtitle) params.subtitle = p.subtitle
  if (p.start) params.start = String(Math.floor(p.start))
  if (!p.fromStart) params.resume = '1'
  router.push({ pathname: '/player', params } as never)
}

/**
 * Zpět uvnitř hlavní sekce (bez zásobníku nad ní). Nastavuje ji layout sekcí;
 * true = Zpět vyřízené (zaměřilo se menu). Jediný handler Zpět je v root
 * layoutu, aby pořadí registrací BackHandleru nerozhodovalo o chování.
 */
let sectionBack: (() => boolean) | null = null
export function setSectionBack(fn: (() => boolean) | null) {
  sectionBack = fn
}
export const handleSectionBack = () => sectionBack?.() ?? false

/**
 * Klávesa Menu na tvOS. Aplikace ji dostává jen, když má co udělat: mimo
 * Domů vždy, na Domů jen s fokusem v obsahu (Zpět vede na první položku,
 * pak do menu). Z bočního menu na Domů a na obrazovce párování patří
 * systému, který aplikaci zavře (požadavek App Store).
 */
const menuKey = { atRoot: true, inMain: false, sectionMenu: false }
export function setMenuKeyState(patch: Partial<typeof menuKey>) {
  Object.assign(menuKey, patch)
  if (!isTVOS) return
  if (!menuKey.atRoot || (menuKey.inMain && !menuKey.sectionMenu)) TVEventControl.enableTVMenuKey()
  else TVEventControl.disableTVMenuKey()
}

/**
 * Zpět na televizi nejdřív vrací na první položku stránky úplně nahoře, až
 * odtud do menu. Stránka (Domů, knihovna) si sem zaregistruje přesun:
 * true = fokus se přesunul nahoru, false = už tam byl (pak přijde menu).
 */
let sectionTop: (() => boolean) | null = null
export const goSectionTop = () => sectionTop?.() ?? false
export function useSectionTop(fn: () => boolean) {
  const latest = useRef(fn)
  latest.current = fn
  useEffect(() => {
    const handler = () => latest.current()
    sectionTop = handler
    return () => {
      if (sectionTop === handler) sectionTop = null
    }
  }, [])
}
