import { StyleSheet, View } from 'react-native'
import { Image } from 'expo-image'
import { useTranslation } from 'react-i18next'
import { UserRoundIcon } from 'lucide-react-native'
import { profileUrl, type Movie, type PersonDetail, type Show } from 'sceniter-shared'
import { PosterCard } from '@/components/Cards'
import { useLayout } from '@/lib/device'
import { openMovie, openShow } from '@/lib/nav'
import { posterImage } from '@/lib/titles'
import { ph, sp } from '@/theme'
import { BackLink, Screen } from './Screen'
import { GlassCard, Heading, Muted, SectionTitle } from './ui'

const GAP = 12
const PHOTO = 88

/** Mřížka plakátů přes šířku obsahu – filmografie je dlouhá, police by se nekonečně posouvala. */
function PosterGrid<T extends Movie | Show>({ title, items, onOpen }: { title: string; items: T[]; onOpen: (x: T) => void }) {
  const { width, insets } = useLayout()
  if (items.length === 0) return null
  const available = width - insets.left - insets.right - sp.md * 2
  const columns = Math.max(3, Math.floor((available + GAP) / (100 + GAP)))
  const w = Math.floor((available - GAP * (columns - 1)) / columns)
  return (
    <View style={styles.section}>
      <SectionTitle style={{ marginBottom: sp.sm + 4 }}>{title}</SectionTitle>
      <View style={styles.grid}>
        {items.map((x) => (
          <PosterCard key={x.id} width={w} title={x.title} subtitle={x.year ? String(x.year) : undefined} image={posterImage(x)} onPress={() => onOpen(x)} />
        ))}
      </View>
    </View>
  )
}

/** Osoba na telefonu: skleněná hlavička s fotkou, pod ní mřížky filmů a seriálů. */
export function PersonPhone({ person: p }: { person: PersonDetail }) {
  const { t } = useTranslation()
  const movies = p.credits.flatMap((c) => (c.movie ? [c.movie] : []))
  const shows = p.credits.flatMap((c) => (c.show ? [c.show] : []))
  const photo = profileUrl(p, PHOTO * 3)
  return (
    <Screen>
      <BackLink />
      <GlassCard glow style={styles.head}>
        <View style={styles.photo}>
          {photo ? (
            <Image source={photo} style={StyleSheet.absoluteFill} contentFit="cover" cachePolicy="memory-disk" transition={150} />
          ) : (
            <UserRoundIcon size={36} color={ph.mutedForeground} strokeWidth={1.5} />
          )}
        </View>
        <View style={{ flex: 1 }}>
          <Heading size={26}>{p.name}</Heading>
          <Muted size={14} style={{ marginTop: 4 }}>
            {[
              movies.length ? t('video.person.moviesCount', { count: movies.length }) : null,
              shows.length ? t('video.person.showsCount', { count: shows.length }) : null,
            ]
              .filter(Boolean)
              .join(' · ')}
          </Muted>
        </View>
      </GlassCard>
      <PosterGrid title={t('video.person.movies')} items={movies} onOpen={(m) => openMovie(m.id)} />
      <PosterGrid title={t('video.person.shows')} items={shows} onOpen={(s) => openShow(s.id)} />
    </Screen>
  )
}

const styles = StyleSheet.create({
  head: { flexDirection: 'row', alignItems: 'center', gap: sp.md },
  photo: {
    width: PHOTO,
    height: PHOTO,
    borderRadius: PHOTO / 2,
    overflow: 'hidden',
    backgroundColor: ph.muted,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 2,
    borderColor: ph.glassEdge,
  },
  section: { marginTop: sp.xl },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: GAP, rowGap: sp.md },
})
