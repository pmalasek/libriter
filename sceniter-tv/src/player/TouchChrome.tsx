import { useEffect, useMemo, useRef, useState, type ComponentType } from 'react'
import { Animated, PanResponder, Pressable, StyleSheet, Text, View, type GestureResponderEvent, type HostInstance } from 'react-native'
import { LinearGradient } from 'expo-linear-gradient'
import { router } from 'expo-router'
import { useTranslation } from 'react-i18next'
import {
  ArrowLeftIcon,
  PauseIcon,
  PlayIcon,
  RotateCcwIcon,
  RotateCwIcon,
  SkipBackIcon,
  SkipForwardIcon,
  SubtitlesIcon,
  TvIcon,
  type LucideProps,
} from 'lucide-react-native'
import { formatClock, languageName, trackLabel, type AspectRatio, type Playback } from 'sceniter-shared'
import { Sheet, SheetOption } from '@/components/Sheet'
import { useLayout } from '@/lib/device'
import { Eyebrow, Muted, PButton } from '@/phone/ui'
import { fonts, ph, sp } from '@/theme'

const SKIP = 10
/** Dvě ťuknutí do této doby na stejné straně = přetočení. */
const DOUBLE_TAP_MS = 260

/**
 * Ovládání přehrávače na telefonu. Ťuknutí do obrazu ukáže / skryje lištu,
 * dvojité ťuknutí vlevo / vpravo přetočí o 10 s, časová osa jde táhnout.
 * Logiku (přetáčení, ukládání pozice, další díl) dál drží app/player.tsx –
 * tady jsou jen dotykové vstupy a vzhled.
 */
export function TouchChrome({
  title,
  subtitle,
  time,
  duration,
  available,
  readyFrom = 0,
  scrubTo,
  paused,
  visible,
  nextLabel,
  onToggle,
  onSkip,
  onScrub,
  onScrubEnd,
  onPlayPause,
  onTracks,
  onRestart,
  onNext,
  onShow,
}: {
  title: string
  subtitle?: string
  time: number
  duration: number
  available?: number
  readyFrom?: number
  scrubTo?: number
  paused: boolean
  visible: boolean
  nextLabel?: string
  /** Ťuknutí do prázdného místa: ukázat / skrýt lištu. */
  onToggle: () => void
  onSkip: (delta: number) => void
  /** Tažení časové osy: cíl v sekundách (ještě se nepřetáčí). */
  onScrub: (target: number) => void
  /** Puštění časové osy: přetočit na poslední cíl. */
  onScrubEnd: () => void
  onPlayPause: () => void
  onTracks: () => void
  onRestart: () => void
  onNext: () => void
  onShow?: () => void
}) {
  const { t } = useTranslation()
  const { width, insets } = useLayout()
  const opacity = useRef(new Animated.Value(visible ? 1 : 0)).current
  useEffect(() => {
    Animated.timing(opacity, {
      toValue: visible ? 1 : 0,
      duration: 180,
      useNativeDriver: true,
    }).start()
  }, [opacity, visible])

  // ---- ťuknutí do obrazu ----
  const last = useRef({ at: 0, side: 0 })
  const pending = useRef<ReturnType<typeof setTimeout>>(undefined)
  const [flash, setFlash] = useState<{ side: number; seconds: number } | null>(null)
  const flashTimer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(
    () => () => {
      clearTimeout(pending.current)
      clearTimeout(flashTimer.current)
    },
    [],
  )
  const onTap = (e: GestureResponderEvent) => {
    const x = e.nativeEvent.pageX
    const side = x < width * 0.35 ? -1 : x > width * 0.65 ? 1 : 0
    const now = Date.now()
    if (side !== 0 && last.current.side === side && now - last.current.at < DOUBLE_TAP_MS) {
      // Druhé (a každé další rychlé) ťuknutí: přetočit, lištu nepřepínat.
      clearTimeout(pending.current)
      last.current.at = now
      onSkip(side * SKIP)
      setFlash((f) => ({
        side,
        seconds: (f?.side === side ? f.seconds : 0) + SKIP,
      }))
      clearTimeout(flashTimer.current)
      flashTimer.current = setTimeout(() => setFlash(null), 700)
      return
    }
    last.current = { at: now, side }
    clearTimeout(pending.current)
    // Uprostřed hned; po stranách až po čekání na případné druhé ťuknutí.
    if (side === 0) onToggle()
    else pending.current = setTimeout(onToggle, DOUBLE_TAP_MS)
  }

  // ---- časová osa ----
  const shown = scrubTo ?? time
  const ratio = duration > 0 ? Math.min(1, shown / duration) : 0
  const played = duration > 0 ? Math.min(1, time / duration) : 0
  const ready = duration > 0 && available !== undefined ? Math.min(1, available / duration) : 1
  const readyStart = duration > 0 ? Math.min(ready, readyFrom / duration) : 0

  const [dragging, setDragging] = useState(false)
  const bar = useRef<HostInstance>(null)
  const geo = useRef({ x: 0, w: 1 })
  const latest = useRef({ duration, onScrub, onScrubEnd })
  latest.current = { duration, onScrub, onScrubEnd }
  const pan = useMemo(() => {
    const at = (pageX: number) => {
      const r = Math.max(0, Math.min(1, (pageX - geo.current.x) / geo.current.w))
      return Math.max(0, Math.min(latest.current.duration - 1, r * latest.current.duration))
    }
    const end = () => {
      setDragging(false)
      latest.current.onScrubEnd()
    }
    return PanResponder.create({
      onStartShouldSetPanResponder: () => latest.current.duration > 0,
      onMoveShouldSetPanResponder: () => latest.current.duration > 0,
      // Svislý pohyb prstu nesmí tažení předat jinému prvku.
      onPanResponderTerminationRequest: () => false,
      onPanResponderGrant: (e) => {
        setDragging(true)
        latest.current.onScrub(at(e.nativeEvent.pageX))
      },
      onPanResponderMove: (e) => latest.current.onScrub(at(e.nativeEvent.pageX)),
      onPanResponderRelease: end,
      onPanResponderTerminate: end,
    })
  }, [])
  const measure = () =>
    bar.current?.measureInWindow((x, _y, w) => {
      geo.current = { x, w: w || 1 }
    })

  const padX = Math.max(insets.left, insets.right, sp.md) + sp.sm
  return (
    <View style={StyleSheet.absoluteFill}>
      <Pressable style={StyleSheet.absoluteFill} onPress={onTap} accessibilityLabel={t('video.player.info')} />

      {flash ? (
        <View pointerEvents="none" style={[styles.flash, flash.side < 0 ? { left: width * 0.12 } : { right: width * 0.12 }]}>
          {flash.side < 0 ? <RotateCcwIcon size={22} color="#fff" /> : <RotateCwIcon size={22} color="#fff" />}
          <Text style={styles.flashText}>{`${flash.side < 0 ? '−' : '+'}${flash.seconds} s`}</Text>
        </View>
      ) : null}

      <Animated.View style={[StyleSheet.absoluteFill, { opacity }]} pointerEvents={visible ? 'box-none' : 'none'}>
        <LinearGradient
          colors={['rgba(0,0,0,0.7)', 'transparent']}
          style={[
            styles.top,
            {
              paddingLeft: padX,
              paddingRight: padX,
              paddingTop: Math.max(insets.top, sp.sm + 4),
            },
          ]}
          pointerEvents="box-none"
        >
          <RoundButton icon={ArrowLeftIcon} label={t('video.player.back')} onPress={() => router.back()} />
          <View style={styles.titles} pointerEvents="none">
            <Text style={styles.title} numberOfLines={1}>
              {title}
            </Text>
            {subtitle ? (
              <Muted size={13} numberOfLines={1} style={styles.subtitle}>
                {subtitle}
              </Muted>
            ) : null}
          </View>
          <RoundButton icon={SubtitlesIcon} label={t('video.tv.player.tracks')} onPress={onTracks} />
        </LinearGradient>

        <View style={styles.center} pointerEvents="box-none">
          <RoundButton icon={RotateCcwIcon} label={t('video.player.skipBack')} size={52} onPress={() => onSkip(-SKIP)} />
          <RoundButton
            icon={paused ? PlayIcon : PauseIcon}
            label={t(paused ? 'video.player.play' : 'video.player.pause')}
            size={72}
            filled
            onPress={onPlayPause}
          />
          <RoundButton icon={RotateCwIcon} label={t('video.player.skipForward')} size={52} onPress={() => onSkip(SKIP)} />
        </View>

        <LinearGradient
          colors={['transparent', 'rgba(0,0,0,0.8)']}
          style={[
            styles.bottom,
            {
              paddingLeft: padX,
              paddingRight: padX,
              paddingBottom: Math.max(insets.bottom, sp.sm + 4),
            },
          ]}
          pointerEvents="box-none"
        >
          <View style={styles.seekRow}>
            <Text style={styles.time}>{formatClock(shown)}</Text>
            <View
              style={styles.seek}
              {...pan.panHandlers}
              onLayout={measure}
              onTouchStart={measure}
              accessibilityRole="adjustable"
              accessibilityLabel={t('video.player.position')}
            >
              <View ref={bar} style={[styles.bar, dragging && styles.barActive]}>
                {ready < 1 || readyStart > 0 ? (
                  <View
                    style={[
                      styles.ready,
                      {
                        left: `${readyStart * 100}%`,
                        width: `${(ready - readyStart) * 100}%`,
                      },
                    ]}
                  />
                ) : null}
                <View style={[styles.played, { width: `${played * 100}%` }]} />
                {scrubTo !== undefined ? <View style={[styles.scrubFill, { width: `${ratio * 100}%` }]} /> : null}
                <View style={[styles.knob, dragging && styles.knobActive, { left: `${ratio * 100}%` }]} />
              </View>
            </View>
            <Text style={[styles.time, styles.timeDim]}>{duration > 0 ? `−${formatClock(Math.max(0, duration - shown))}` : ''}</Text>
          </View>
          <View style={styles.actions}>
            <PillButton icon={SkipBackIcon} label={t('video.tv.player.restart')} onPress={onRestart} />
            {onShow ? <PillButton icon={TvIcon} label={t('video.tv.player.showDetail')} onPress={onShow} /> : null}
            {nextLabel ? (
              <PillButton icon={SkipForwardIcon} label={t('video.tv.player.nextEpisode', { episode: nextLabel })} onPress={onNext} />
            ) : null}
          </View>
        </LinearGradient>
      </Animated.View>
    </View>
  )
}

type Icon = ComponentType<LucideProps>

function RoundButton({
  icon: Icon,
  label,
  onPress,
  size = 40,
  filled = false,
}: {
  icon: Icon
  label: string
  onPress: () => void
  size?: number
  filled?: boolean
}) {
  return (
    <Pressable
      onPress={onPress}
      hitSlop={8}
      accessibilityRole="button"
      accessibilityLabel={label}
      style={({ pressed }) => [
        styles.round,
        { width: size, height: size, borderRadius: size / 2 },
        filled && styles.roundFilled,
        pressed && { opacity: 0.7 },
      ]}
    >
      <Icon
        size={Math.round(size * (filled ? 0.42 : 0.48))}
        color={filled ? ph.primaryForeground : '#fff'}
        fill={filled ? ph.primaryForeground : 'transparent'}
        strokeWidth={2.2}
      />
    </Pressable>
  )
}

function PillButton({ icon: Icon, label, onPress }: { icon: Icon; label: string; onPress: () => void }) {
  return (
    <Pressable onPress={onPress} accessibilityRole="button" style={({ pressed }) => [styles.pill, pressed && { opacity: 0.7 }]}>
      <Icon size={16} color="#fff" strokeWidth={2.2} />
      <Text style={styles.pillText} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  )
}

/** Zvuk, titulky a poměr stran na telefonu: spodní panel místo televizního. */
const ASPECTS: AspectRatio[] = ['4:3', '16:9']

export function TracksSheet({
  pb,
  subtitleKey,
  aspect,
  onAspect,
  onAudio,
  onSubtitle,
  onClose,
}: {
  pb: Playback
  subtitleKey: string
  aspect: AspectRatio | null
  onAspect: (ratio: AspectRatio | null) => void
  onAudio: (index: number) => void
  onSubtitle: (key: string) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const subLabel = (s: Playback['subtitles'][number]) =>
    [languageName(s.language) ?? t('video.detail.unknownTrack', { index: s.key }), s.title, s.forced ? t('video.detail.forced') : null]
      .filter(Boolean)
      .join(' · ')
  return (
    <Sheet title={t('video.tv.player.tracks')} onClose={onClose}>
      {pb.audio.length > 0 ? (
        <>
          <Eyebrow style={styles.section}>{t('video.player.audio')}</Eyebrow>
          {pb.audio.map((a) => (
            <SheetOption
              key={a.index}
              label={trackLabel(a)}
              selected={a.index === pb.audio_index}
              onPress={() => (a.index === pb.audio_index ? onClose() : onAudio(a.index))}
            />
          ))}
        </>
      ) : null}
      <Eyebrow style={styles.section}>{t('video.player.subtitles')}</Eyebrow>
      <SheetOption label={t('video.player.subtitlesOff')} selected={subtitleKey === ''} onPress={() => onSubtitle('')} />
      {pb.subtitles.map((s) => (
        <SheetOption key={s.key} label={subLabel(s)} selected={s.key === subtitleKey} onPress={() => onSubtitle(s.key)} />
      ))}
      {pb.unsupported_subtitles.length > 0 ? (
        <Muted size={12} style={styles.note}>
          {t('video.player.unsupportedSubtitles')}
        </Muted>
      ) : null}
      <Eyebrow style={styles.section}>{t('video.player.aspect')}</Eyebrow>
      <SheetOption label={t('video.player.aspectAuto')} selected={aspect === null} onPress={() => onAspect(null)} />
      {ASPECTS.map((r) => (
        <SheetOption key={r} label={r} selected={aspect === r} onPress={() => onAspect(r)} />
      ))}
      <Muted size={12} style={styles.note}>
        {t(`video.player.mode.${pb.mode}`)} · {t('video.player.aspectHint')}
      </Muted>
    </Sheet>
  )
}

const styles = StyleSheet.create({
  top: {
    position: 'absolute',
    left: 0,
    right: 0,
    top: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: sp.sm + 4,
    paddingBottom: 48,
  },
  titles: { flex: 1 },
  title: { color: '#fff', fontFamily: fonts.bodyBold, fontSize: 16 },
  subtitle: { color: 'rgba(255,255,255,0.75)' },
  center: {
    ...StyleSheet.absoluteFill,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 48,
  },
  bottom: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    paddingTop: 56,
  },
  seekRow: { flexDirection: 'row', alignItems: 'center', gap: sp.sm + 4 },
  time: {
    color: '#fff',
    fontFamily: fonts.bodyMedium,
    fontSize: 13,
    minWidth: 48,
    fontVariant: ['tabular-nums'],
  },
  timeDim: { color: 'rgba(255,255,255,0.75)', textAlign: 'right' },
  // Vysoká plocha pro prst, tenká lišta uvnitř.
  seek: { flex: 1, height: 36, justifyContent: 'center' },
  bar: {
    height: 4,
    borderRadius: 2,
    backgroundColor: 'rgba(255,255,255,0.25)',
    justifyContent: 'center',
  },
  barActive: { height: 6, borderRadius: 3 },
  ready: {
    position: 'absolute',
    top: 0,
    bottom: 0,
    borderRadius: 2,
    backgroundColor: 'rgba(255,255,255,0.45)',
  },
  played: {
    position: 'absolute',
    left: 0,
    top: 0,
    bottom: 0,
    borderRadius: 2,
    backgroundColor: '#fff',
  },
  scrubFill: {
    position: 'absolute',
    left: 0,
    top: 0,
    bottom: 0,
    borderRadius: 2,
    backgroundColor: ph.primary,
  },
  knob: {
    position: 'absolute',
    width: 14,
    height: 14,
    marginLeft: -7,
    borderRadius: 7,
    backgroundColor: '#fff',
  },
  knobActive: {
    width: 22,
    height: 22,
    marginLeft: -11,
    borderRadius: 11,
    backgroundColor: ph.primary,
  },
  actions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: sp.sm,
    marginTop: sp.xs,
  },
  round: {
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: 'rgba(0,0,0,0.35)',
  },
  roundFilled: { backgroundColor: ph.primary },
  pill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    height: 34,
    paddingHorizontal: 14,
    borderRadius: 17,
    backgroundColor: 'rgba(255,255,255,0.14)',
    maxWidth: 280,
  },
  pillText: {
    color: '#fff',
    fontFamily: fonts.bodyMedium,
    fontSize: 13,
    flexShrink: 1,
  },
  flash: {
    position: 'absolute',
    top: '42%',
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 14,
    paddingVertical: 8,
    borderRadius: 20,
    backgroundColor: 'rgba(0,0,0,0.55)',
  },
  flashText: { color: '#fff', fontFamily: fonts.bodyBold, fontSize: 14 },
  error: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center', backgroundColor: 'rgba(0,0,0,0.75)' },
  errorText: { color: '#fff', fontFamily: fonts.bodyMedium, fontSize: 17, lineHeight: 24, textAlign: 'center', maxWidth: 560 },
  errorActions: { flexDirection: 'row', gap: sp.sm + 4, marginTop: sp.lg },
  section: { marginTop: sp.md, marginBottom: sp.xs, marginHorizontal: sp.md },
  note: { marginHorizontal: sp.md, marginTop: sp.sm },
})

/** Chyba přehrávání na telefonu: hláška a tlačítka mimo výřez displeje. */
export function PlayerError({ message, onRetry }: { message: string; onRetry: () => void }) {
  const { t } = useTranslation()
  const { insets } = useLayout()
  const pad = Math.max(insets.left, insets.right, sp.lg)
  return (
    <View style={[styles.error, { paddingLeft: pad, paddingRight: pad }]}>
      <Text style={styles.errorText}>{message}</Text>
      <View style={styles.errorActions}>
        <PButton icon={RotateCcwIcon} label={t('video.player.retry')} onPress={onRetry} />
        <PButton variant="outline" icon={ArrowLeftIcon} label={t('video.player.back')} onPress={() => router.back()} />
      </View>
    </View>
  )
}

/** Šipka zpět při načítání – na iPhonu jinak není jak odejít. */
export function LoadingBack() {
  const { t } = useTranslation()
  const { insets } = useLayout()
  const pad = Math.max(insets.left, sp.md) + sp.sm
  return (
    <View
      style={{
        position: 'absolute',
        left: pad,
        top: Math.max(insets.top, sp.sm + 4),
      }}
    >
      <RoundButton icon={ArrowLeftIcon} label={t('video.player.back')} onPress={() => router.back()} />
    </View>
  )
}
