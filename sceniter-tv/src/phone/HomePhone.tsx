import { useState } from 'react'
import { StyleSheet, View } from 'react-native'
import { router } from 'expo-router'
import { Image } from 'expo-image'
import { useTranslation } from 'react-i18next'
import { InfoIcon, PlayIcon } from 'lucide-react-native'
import { canResume, formatClock, type ContinueItem, type Movie, type Show, type WatchlistItem } from 'sceniter-shared'
import { useHome } from '@/api/queries'
import { useAuth } from '@/auth/AuthProvider'
import { PosterCard, WideCard } from '@/components/Cards'
import { Row } from '@/components/Row'
import { ErrorView, Loading } from '@/components/States'
import { continueCard, continueKey, openContinue, playContinue } from '@/lib/continue'
import { pathOf } from '@/lib/navItems'
import { openMovie, openShow } from '@/lib/nav'
import { backdropImage, movieHero, posterImage, showHero, type HeroInfo } from '@/lib/titles'
import { card, pr, sp } from '@/theme'
import { EmptyState } from './EmptyState'
import { Screen } from './Screen'
import { ActionRow, Eyebrow, GlassCard, Heading, HeroLayout, Muted, PButton, Progress } from './ui'

/**
 * Domů na telefonu podle Libriteru: nahoře skleněná karta s tím, na co se
 * navazuje (jinak novinka z knihovny), pod ní police – rozkoukané, knihovny
 * s „Zobrazit vše“ a Chci vidět. Stažením dolů se obnoví.
 */
export function HomePhone() {
  const { t } = useTranslation()
  const home = useHome()
  const [refreshing, setRefreshing] = useState(false)
  const data = home.data

  if (!data) return home.isError ? <ErrorView onRetry={() => void home.refetch()} /> : <Loading />

  const refresh = () => {
    setRefreshing(true)
    void home.refetch().finally(() => setRefreshing(false))
  }

  const empty = data.libraries.length === 0 && data.continue.length === 0
  const [first, ...rest] = data.continue
  const featured = first
    ? undefined
    : data.libraries.flatMap((l) => [...l.movies.map(movieHero), ...l.shows.map(showHero)]).find((h) => h.backdrop)

  return (
    <Screen tabs refreshing={refreshing} onRefresh={refresh}>
      <Greeting />
      {empty ? <EmptyState title={t('video.home.noLibrariesTitle')} description={t('video.home.noLibrariesDescription')} /> : null}
      {first ? <ContinueHero item={first} /> : featured ? <FeaturedHero info={featured} /> : null}

      <Row<ContinueItem>
        title={t('video.home.continue')}
        items={rest}
        itemWidth={card.wideW}
        keyOf={continueKey}
        render={(c) => <WideCard {...continueCard(c)} onPress={() => playContinue(c)} />}
      />

      {data.libraries.map(({ library, movies, shows }) =>
        library.kind === 'movie' ? (
          <Row<Movie>
            key={library.id}
            title={library.name}
            items={movies}
            itemWidth={card.posterW}
            keyOf={(m) => m.id}
            onShowAll={() => router.replace(pathOf(`lib:${library.id}`) as never)}
            render={(m) => (
              <PosterCard
                title={m.title}
                subtitle={m.year ? String(m.year) : undefined}
                image={posterImage(m)}
                onPress={() => openMovie(m.id)}
              />
            )}
          />
        ) : (
          <Row<Show>
            key={library.id}
            title={library.name}
            items={shows}
            itemWidth={card.posterW}
            keyOf={(s) => s.id}
            onShowAll={() => router.replace(pathOf(`lib:${library.id}`) as never)}
            render={(s) => (
              <PosterCard
                title={s.title}
                subtitle={t('video.shows.episodes', { count: s.episode_count })}
                image={posterImage(s)}
                onPress={() => openShow(s.id)}
              />
            )}
          />
        ),
      )}

      <Row<WatchlistItem>
        title={t('video.home.watchlist')}
        items={data.watchlist}
        itemWidth={card.posterW}
        keyOf={(w) => `${w.kind}${w.movie?.id ?? w.show?.id}`}
        render={(w) => {
          const title = w.movie ?? w.show!
          return (
            <PosterCard
              title={title.title}
              subtitle={title.year ? String(title.year) : undefined}
              image={posterImage(title)}
              onPress={() => (w.movie ? openMovie(w.movie.id) : openShow(w.show!.id))}
            />
          )
        }}
      />
    </Screen>
  )
}

/** „Vítejte zpět, …“ nad hero – jako hlavička Domů na webu. */
function Greeting() {
  const { t } = useTranslation()
  const { user } = useAuth()
  const name = user?.display_name?.split(' ')[0]
  return (
    <View style={styles.greeting}>
      <Eyebrow>Sceniter</Eyebrow>
      <Heading size={26} numberOfLines={1}>
        {name ? t('layout.home.greeting', { name }) : t('layout.home.greetingAnonymous')}
      </Heading>
    </View>
  )
}

/** Obrázek 16:9 v hero kartě s průběhem dole. */
function HeroImage({ uri, progress }: { uri?: string; progress?: number }) {
  if (!uri) return null
  return (
    <View style={styles.image}>
      <Image source={uri} style={StyleSheet.absoluteFill} contentFit="cover" transition={150} cachePolicy="memory-disk" />
      {progress ? <Progress ratio={progress} style={styles.imageProgress} /> : null}
    </View>
  )
}

function ContinueHero({ item }: { item: ContinueItem }) {
  const { t } = useTranslation()
  const c = continueCard(item)
  const ep = item.episode
  const backdrop = item.movie ? backdropImage(item.movie) : item.show ? backdropImage(item.show) : c.image
  const resume = !item.next && canResume(item.progress)
  const label =
    item.next && ep
      ? t('video.detail.playEpisode', { season: ep.season, episode: ep.number })
      : resume
        ? t('video.detail.resume', {
            time: formatClock(item.progress!.position_sec),
          })
        : t('video.detail.play')
  return (
    <GlassCard glow backdrop={backdrop}>
      <HeroLayout image={<HeroImage uri={backdrop ?? c.image} progress={c.progress} />}>
        <Eyebrow style={styles.eyebrow}>{t('video.home.continue')}</Eyebrow>
        <Heading size={24} numberOfLines={2}>
          {c.title}
        </Heading>
        {c.subtitle ? (
          <Muted size={14} numberOfLines={1} style={{ marginTop: 4 }}>
            {c.subtitle}
          </Muted>
        ) : null}
        <ActionRow style={styles.actions}>
          <PButton size="lg" icon={PlayIcon} label={label} onPress={() => playContinue(item)} style={styles.grow} />
          <PButton
            size="icon"
            variant="outline"
            icon={InfoIcon}
            accessibilityLabel={t('video.home.moreInfo')}
            onPress={() => openContinue(item)}
            style={{ height: 46, width: 46 }}
          />
        </ActionRow>
      </HeroLayout>
    </GlassCard>
  )
}

function FeaturedHero({ info }: { info: HeroInfo }) {
  const { t } = useTranslation()
  const [kind, id] = [info.key[0], info.key.slice(1)]
  const open = () => (kind === 'm' ? openMovie(id) : openShow(id))
  return (
    <GlassCard glow backdrop={info.backdrop}>
      <HeroLayout image={<HeroImage uri={info.backdrop} />}>
        <Eyebrow style={styles.eyebrow}>{t('video.home.featured')}</Eyebrow>
        <Heading size={24} numberOfLines={2}>
          {info.title}
        </Heading>
        {info.meta ? (
          <Muted size={14} numberOfLines={1} style={{ marginTop: 4 }}>
            {info.meta}
          </Muted>
        ) : null}
        {info.overview ? (
          <Muted size={14} numberOfLines={3} style={{ marginTop: 8 }}>
            {info.overview}
          </Muted>
        ) : null}
        <ActionRow style={styles.actions}>
          <PButton size="lg" icon={InfoIcon} label={t('video.home.moreInfo')} onPress={open} style={styles.grow} />
        </ActionRow>
      </HeroLayout>
    </GlassCard>
  )
}

const styles = StyleSheet.create({
  greeting: { marginBottom: sp.md, gap: 4 },
  image: {
    aspectRatio: 16 / 9,
    borderRadius: pr.xl,
    overflow: 'hidden',
    marginBottom: sp.md,
    backgroundColor: 'rgba(0,0,0,0.25)',
  },
  imageProgress: { position: 'absolute', left: 10, right: 10, bottom: 10 },
  eyebrow: { marginBottom: 6 },
  actions: { marginTop: sp.lg - 4 },
  grow: { flexGrow: 1 },
})
