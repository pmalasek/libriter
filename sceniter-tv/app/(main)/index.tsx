import { useEffect, useRef, useState } from 'react'
import { ScrollView, StyleSheet, View, type ScrollViewInstance } from 'react-native'
import { useTranslation } from 'react-i18next'
import { type ContinueItem, type Movie, type Show, type WatchlistItem } from 'sceniter-shared'
import { useDebouncedPrefetch, useHome } from '@/api/queries'
import { Backdrop } from '@/components/Backdrop'
import { PosterCard, WideCard } from '@/components/Cards'
import { Hero } from '@/components/Hero'
import { Row } from '@/components/Row'
import { NAV_COLLAPSED } from '@/components/SideNav'
import { Empty, ErrorView, Loading } from '@/components/States'
import { continueCard, continueHero, continueKey, playContinue } from '@/lib/continue'
import { isTV } from '@/lib/device'
import { createFocusStore, useSettled } from '@/lib/focusStore'
import { openMovie, openShow, useSectionTop } from '@/lib/nav'
import { movieHero, posterImage, showHero, type HeroInfo } from '@/lib/titles'
import { HomePhone } from '@/phone/HomePhone'
import { card, px } from '@/theme'

const INSET = NAV_COLLAPSED + px(32)

function HeroArea({ store }: { store: ReturnType<typeof createFocusStore<HeroInfo>> }) {
  const info = store.use()
  const backdrop = useSettled(info?.backdrop, 220)
  return (
    <>
      <Backdrop uri={backdrop} />
      <Hero info={info} inset={INSET} />
    </>
  )
}

/** Domů: na televizi hero podle fokusu a řady pod ním, na telefonu vlastní rozložení. */
export default function HomeScreen() {
  return isTV ? <HomeTV /> : <HomePhone />
}

function HomeTV() {
  const { t } = useTranslation()
  const home = useHome()
  const prefetch = useDebouncedPrefetch()
  const store = useRef(createFocusStore<HeroInfo>()).current
  // Výchozí fokus jen do prvního zaměření – obnova dat ze serveru (po datech
  // z cache) jinak vrátí fokus na první kartu uprostřed listování.
  const focusedOnce = useRef(false)
  // Fokus je na první kartě první řady (Zpět odtud jde do menu).
  const atTop = useRef(true)
  // Zpět hluboko ve stránce: první řada se přemontuje od začátku a její
  // první karta dostane fokus jako při otevření stránky.
  const [topGen, setTopGen] = useState(0)
  const scrollRef = useRef<ScrollViewInstance>(null)

  const focus = (info: HeroInfo | undefined, prefetchTitle?: [kind: 'movie' | 'show', id: string], top = false) => {
    focusedOnce.current = true
    atTop.current = top
    if (info) store.set(info)
    if (prefetchTitle) prefetch(...prefetchTitle)
  }

  const data = home.data
  // Klíč první vykreslené řady (Row s prázdnými položkami se nevykreslí).
  const firstRow = !data
    ? null
    : data.continue.length > 0
      ? 'continue'
      : (data.libraries.find((l) => (l.library.kind === 'movie' ? l.movies : l.shows).length > 0)?.library.id ??
        (data.watchlist.length > 0 ? 'watchlist' : null))
  const rowKey = (k: string) => (k === firstRow ? `${k}:${topGen}` : k)

  useSectionTop(() => {
    if (atTop.current || !firstRow) return false
    focusedOnce.current = false
    atTop.current = true
    scrollRef.current?.scrollTo({ y: 0, animated: true })
    setTopGen((n) => n + 1)
    return true
  })
  // Výchozí hero, než uživatel na něco najede.
  useEffect(() => {
    if (!data || store.get()) return
    const first =
      (data.continue[0] && continueHero(data.continue[0])) ||
      data.libraries.flatMap((l) => [...l.movies.map(movieHero), ...l.shows.map(showHero)]).find((h) => h.backdrop)
    if (first) store.set(first)
  }, [data, store])

  if (!data) {
    if (home.isError) return <ErrorView onRetry={() => void home.refetch()} />
    return <Loading />
  }
  if (data.libraries.length === 0 && data.continue.length === 0) {
    return <Empty title={t('video.home.noLibrariesTitle')} description={t('video.home.noLibrariesDescription')} />
  }

  let preferred = !focusedOnce.current
  const takePreferred = () => {
    const p = preferred
    preferred = false
    return p
  }

  return (
    <View style={styles.root}>
      <HeroArea store={store} />
      <ScrollView ref={scrollRef} style={styles.rows} contentContainerStyle={styles.rowsContent} showsVerticalScrollIndicator={false}>
        <Row<ContinueItem>
          key={rowKey('continue')}
          title={t('video.home.continue')}
          items={data.continue}
          inset={INSET}
          itemWidth={card.wideW}
          keyOf={continueKey}
          render={(c, i) => {
            const ep = c.episode
            return (
              <WideCard
                {...continueCard(c)}
                hasTVPreferredFocus={i === 0 && takePreferred()}
                onFocus={() =>
                  focus(
                    continueHero(c),
                    c.kind === 'movie' && c.movie ? ['movie', c.movie.id] : ep ? ['show', ep.show_id] : undefined,
                    i === 0 && firstRow === 'continue',
                  )
                }
                onPress={() => playContinue(c)}
              />
            )
          }}
        />

        {data.libraries.map(({ library, movies, shows }) =>
          library.kind === 'movie' ? (
            <Row<Movie>
              key={rowKey(library.id)}
              title={t('video.home.inLibrary', { name: library.name })}
              items={movies}
              inset={INSET}
              itemWidth={card.posterW}
              keyOf={(m) => m.id}
              render={(m, i) => (
                <PosterCard
                  title={m.title}
                  subtitle={m.year ? String(m.year) : undefined}
                  image={posterImage(m)}
                  hasTVPreferredFocus={i === 0 && takePreferred()}
                  onFocus={() => focus(movieHero(m), ['movie', m.id], i === 0 && firstRow === library.id)}
                  onPress={() => openMovie(m.id)}
                />
              )}
            />
          ) : (
            <Row<Show>
              key={rowKey(library.id)}
              title={t('video.home.inLibrary', { name: library.name })}
              items={shows}
              inset={INSET}
              itemWidth={card.posterW}
              keyOf={(s) => s.id}
              render={(s, i) => (
                <PosterCard
                  title={s.title}
                  subtitle={t('video.shows.episodes', { count: s.episode_count })}
                  image={posterImage(s)}
                  hasTVPreferredFocus={i === 0 && takePreferred()}
                  onFocus={() => focus(showHero(s), ['show', s.id], i === 0 && firstRow === library.id)}
                  onPress={() => openShow(s.id)}
                />
              )}
            />
          ),
        )}

        <Row<WatchlistItem>
          key={rowKey('watchlist')}
          title={t('video.home.watchlist')}
          items={data.watchlist}
          inset={INSET}
          itemWidth={card.posterW}
          keyOf={(w) => `${w.kind}${w.movie?.id ?? w.show?.id}`}
          render={(w, i) => {
            const title = w.movie ?? w.show!
            return (
              <PosterCard
                title={title.title}
                subtitle={title.year ? String(title.year) : undefined}
                image={posterImage(title)}
                hasTVPreferredFocus={i === 0 && takePreferred()}
                onFocus={() =>
                  focus(w.movie ? movieHero(w.movie) : showHero(w.show!), [w.kind, title.id], i === 0 && firstRow === 'watchlist')
                }
                onPress={() => (w.movie ? openMovie(w.movie.id) : openShow(w.show!.id))}
              />
            )
          }}
        />
      </ScrollView>
    </View>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  rows: { flex: 1 },
  rowsContent: { paddingBottom: px(120) },
})
