import { Fragment, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native'
import { Image } from 'expo-image'
import { useTranslation } from 'react-i18next'
import { CheckIcon, LayersIcon, PlayIcon } from 'lucide-react-native'
import { episodeCode, formatDuration, progressRatio, type EpisodeWithProgress, type SeasonInfo } from 'sceniter-shared'
import { Sheet, SheetOption } from '@/components/Sheet'
import { wideImage } from '@/lib/titles'
import { ph, pr, sp } from '@/theme'
import { Chip, Muted, Progress, SectionTitle, SelectField, Title } from './ui'

const STILL_W = 132
/** Víc řad než tolik: výběr ze spodního panelu – čipy by zabraly půl obrazovky. */
const MAX_CHIPS = 6

/**
 * Díly seriálu na telefonu: řady jako čipy, díly jako seznam s náhledem –
 * na výšku se čtyři sloupce karet nevejdou a název dílu potřebuje řádek.
 * Další díl na řadě má zvýrazněné pozadí.
 */
export function Episodes({
  seasons,
  season,
  seasonName,
  onSeason,
  episodes,
  fallbackImage,
  upNextId,
  stale,
  onPlay,
}: {
  seasons: SeasonInfo[]
  season: number | undefined
  seasonName: (s: SeasonInfo) => string
  onSeason: (n: number) => void
  episodes: EpisodeWithProgress[] | undefined
  fallbackImage?: string
  upNextId?: string
  stale: boolean
  onPlay: (e: EpisodeWithProgress) => void
}) {
  const { t } = useTranslation()
  const [picking, setPicking] = useState(false)
  const current = seasons.find((x) => x.number === season)
  return (
    <View style={styles.section}>
      <SectionTitle style={{ marginBottom: sp.sm + 4 }}>
        {current ? `${seasonName(current)} · ${t('video.shows.episodes', { count: current.episode_count })}` : t('video.shows.title')}
      </SectionTitle>
      {seasons.length > MAX_CHIPS ? (
        <View style={{ marginBottom: sp.md }}>
          <SelectField icon={LayersIcon} label={current ? seasonName(current) : ''} onPress={() => setPicking(true)} />
        </View>
      ) : seasons.length > 1 ? (
        <View style={styles.chips}>
          {seasons.map((s) => (
            <Chip key={s.id} label={seasonName(s)} selected={s.number === season} onPress={() => onSeason(s.number)} />
          ))}
        </View>
      ) : null}
      {picking ? (
        <Sheet title={t('video.files.season')} onClose={() => setPicking(false)}>
          {seasons.map((s) => (
            <SheetOption
              key={s.id}
              label={`${seasonName(s)} · ${t('video.shows.episodes', { count: s.episode_count })}`}
              selected={s.number === season}
              onPress={() => {
                setPicking(false)
                onSeason(s.number)
              }}
            />
          ))}
        </Sheet>
      ) : null}
      {episodes ? (
        <View style={[styles.list, stale && { opacity: 0.6 }]}>
          {episodes.map((e, i) => {
            const image = wideImage(e.still_path, e.created_at) ?? fallbackImage
            const meta = [episodeCode(e.season, e.number), e.duration_sec ? formatDuration(e.duration_sec) : null].filter(Boolean).join(' · ')
            return (
              <Fragment key={e.id}>
                {i > 0 ? <View style={styles.separator} /> : null}
                <Pressable
                  onPress={() => onPlay(e)}
                  disabled={!e.media_id}
                  accessibilityRole="button"
                  style={({ pressed }) => [styles.row, e.id === upNextId && styles.upNext, pressed && styles.pressed]}
                >
                  <View style={styles.still}>
                    {image ? <Image source={image} style={StyleSheet.absoluteFill} contentFit="cover" cachePolicy="memory-disk" transition={150} /> : null}
                    <View style={styles.playBadge}>
                      {e.progress?.completed ? <CheckIcon size={14} color="#fff" strokeWidth={2.6} /> : <PlayIcon size={13} color="#fff" fill="#fff" />}
                    </View>
                    {!e.progress?.completed ? <Progress ratio={progressRatio(e.progress, e.duration_sec)} style={styles.progress} /> : null}
                  </View>
                  <View style={styles.text}>
                    <Title numberOfLines={2} style={e.id === upNextId ? { color: ph.primary } : undefined}>
                      {e.title || t('video.detail.episode', { number: e.number })}
                    </Title>
                    <Muted size={12} numberOfLines={1}>
                      {e.progress?.completed ? `${meta} · ${t('video.detail.watched')}` : meta}
                    </Muted>
                    {e.overview ? (
                      <Muted size={12} numberOfLines={2} style={{ marginTop: 2 }}>
                        {e.overview}
                      </Muted>
                    ) : null}
                  </View>
                </Pressable>
              </Fragment>
            )
          })}
        </View>
      ) : (
        <ActivityIndicator color={ph.primary} style={{ marginVertical: sp.lg }} />
      )}
    </View>
  )
}

const styles = StyleSheet.create({
  section: { marginTop: sp.xl },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: sp.sm, marginBottom: sp.md },
  list: { borderRadius: pr['2xl'], borderWidth: 1, borderColor: ph.border, backgroundColor: ph.card, overflow: 'hidden' },
  separator: { height: StyleSheet.hairlineWidth, backgroundColor: ph.border, marginHorizontal: sp.md - 4 },
  row: { flexDirection: 'row', gap: sp.sm + 4, padding: sp.sm + 4 },
  upNext: { backgroundColor: ph.accent },
  pressed: { backgroundColor: ph.muted },
  still: { width: STILL_W, height: Math.round((STILL_W * 9) / 16), borderRadius: pr.md, overflow: 'hidden', backgroundColor: ph.muted },
  playBadge: {
    position: 'absolute',
    left: 6,
    top: 6,
    width: 24,
    height: 24,
    borderRadius: 12,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: ph.glassStrong,
  },
  progress: { position: 'absolute', left: 6, right: 6, bottom: 6 },
  text: { flex: 1, gap: 2 },
})
