import { useQueryClient } from '@tanstack/react-query'
import {
  ArrowLeftIcon,
  AudioLinesIcon,
  CaptionsIcon,
  InfoIcon,
  LoaderIcon,
  MaximizeIcon,
  MinimizeIcon,
  PauseIcon,
  PlayIcon,
  RatioIcon,
  RotateCcwIcon,
  RotateCwIcon,
  SkipForwardIcon,
  Volume2Icon,
  VolumeXIcon,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  escalateMode,
  hlsPlaylistInfo,
  keepaliveUrl,
  languageName,
  masterStart,
  newPlayId,
  playbackContext,
  reportPlaybackError,
  setAspectRatio,
  shiftVtt,
  shouldSeekTo,
  stereoFallback,
  stopUrlFromVariant,
  trackLabel,
  variantUrlFromMaster,
  WatchMeter,
  withStart,
  KEEPALIVE_MS,
  NEXT_COUNTDOWN,
  RESUME_AHEAD,
  SAVE_INTERVAL_MS,
  type AspectRatio,
  type Playback,
  type PlaybackErrorRequest,
  type PlaybackMode,
} from 'sceniter-shared'
import { Button } from 'core-web/src/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from 'core-web/src/components/ui/dropdown-menu'
import { cn } from 'core-web/src/lib/utils'
import { saveProgress, usePlayback } from '@/api/hooks'
import { PlayerSeekBar, PlayerVolume } from './PlayerSeekBar'
import { audioLanguage, detectClient, detectProfile, deviceId, hasNativeHls, rememberAudioLanguage } from './profile'

type HlsInstance = import('hls.js/light').default

const ASPECTS: AspectRatio[] = ['4:3', '16:9']

/**
 * Video s vynuceným poměrem stran: největší obdélník daného poměru uprostřed
 * plochy, obraz roztažený do něj (soubor má poměr zapsaný špatně).
 */
function aspectStyle(ratio: AspectRatio): React.CSSProperties {
  const [w, h] = ratio.split(':')
  return { aspectRatio: `${w} / ${h}`, width: `min(100vw, calc(100vh * ${w} / ${h}))`, objectFit: 'fill' }
}

/** Konec části videa, na kterou jde skočit (u rostoucího playlistu roste). */
function seekableEnd(video: HTMLVideoElement): number {
  const r = video.seekable
  if (r.length > 0) return r.end(r.length - 1)
  return Number.isFinite(video.duration) ? video.duration : 0
}

export interface NextUp {
  label: string
  onPlay: () => void
}

export function VideoPlayer({
  mediaId,
  movieId,
  showId,
  episodeId,
  title,
  subtitle,
  startAt,
  onBack,
  next,
}: {
  mediaId: string
  movieId?: string
  /** Seriál dílu – ruční poměr stran se ukládá k němu. */
  showId?: string
  episodeId?: string
  title: string
  subtitle?: string
  /** Pozice, od které pokračovat (s). */
  startAt?: number
  /** Odchod z přehrávače (tlačítko zpět, konec videa bez dalšího dílu). */
  onBack: () => void
  next?: NextUp
}) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [profile] = useState(detectProfile)
  const [client] = useState(detectClient)
  const [lang] = useState(audioLanguage)
  const [audio, setAudio] = useState<number | undefined>()
  const [mode, setMode] = useState<PlaybackMode | undefined>()
  const [subtitleKey, setSubtitleKey] = useState('')
  const [failure, setFailure] = useState<string | null>(null)
  // Čeká se, až bude místo, odkud se pokračuje, k dispozici (rostoucí
  // playlist přebalení).
  const [resuming, setResuming] = useState(false)
  const [currentTime, setCurrentTime] = useState(startAt ?? 0)
  const [videoDuration, setVideoDuration] = useState(0)
  const [available, setAvailable] = useState(0)
  const [buffering, setBuffering] = useState(false)
  const [chrome, setChrome] = useState(true)
  const [countdown, setCountdown] = useState<number | null>(null)

  const playback = usePlayback(mediaId, profile, audio, mode, lang)
  const pb = playback.data

  // Ruční poměr stran platí hned; undefined = podle rozhodnutí ze serveru.
  const [aspectChoice, setAspectChoice] = useState<AspectRatio | null | undefined>()
  const aspect = aspectChoice !== undefined ? aspectChoice : (pb?.aspect_ratio ?? null)
  const changeAspect = (ratio: AspectRatio | null) => {
    setAspectChoice(ratio)
    // Patří celému titulu: filmu, nebo seriálu (i jeho dalším dílům).
    const target = movieId ? (['movie', movieId] as const) : showId ? (['show', showId] as const) : undefined
    // Když se neuloží, pro toto přehrání volba platí dál.
    if (target) void setAspectRatio(target[0], target[1], ratio).catch(() => undefined)
  }

  const videoRef = useRef<HTMLVideoElement>(null)
  const containerRef = useRef<HTMLDivElement>(null)
  const seekTo = useRef<number | undefined>(startAt)
  // Poslední známý čas v souboru (s) – pro ukládání i při přepínání zdroje.
  const timeRef = useRef(startAt ?? 0)
  // Čas (s), od kterého běží aktuální HLS přebalení: 0 přehrávače = offset v souboru.
  const offsetRef = useRef(0)
  const [offset, setOffset] = useState(0)
  // Skok mimo hotovou část přebalení spustí na serveru nový převod od cíle.
  const [seekGen, setSeekGen] = useState(0)
  const seekingRef = useRef(false)
  // Během přepínání zdroje se události ze starého videa ignorují.
  const switchingRef = useRef(false)
  // Dokud se poprvé nerozehrálo, neukládat – převzatá pozice s čerstvým
  // časem by přepsala novější, zapsanou mezitím z jiného zařízení.
  const started = useRef(false)
  const meter = useRef(new WatchMeter())
  const lastSave = useRef(0)
  // Aktuální rozhodnutí pro obsluhy událostí (ukládání pozice, eskalace).
  const pbRef = useRef<Playback | undefined>(pb)
  useEffect(() => {
    pbRef.current = pb
  }, [pb])

  const currentPosition = useCallback(() => seekTo.current ?? (timeRef.current > 0 ? timeRef.current : undefined), [])

  // ---- statistiky přehrávání ----

  // Jedno spuštění souboru = jedno přehrání. Změna stopy, přetočení ani
  // přechod na jiný režim ho nemění, další díl má nové.
  const playId = useMemo(() => (mediaId ? newPlayId() : ''), [mediaId])
  // Vynucený režim (mode) nastavuje jen eskalace po chybě přehrávače.
  const modeRef = useRef(mode)
  useEffect(() => {
    modeRef.current = mode
  }, [mode])
  // Po chybě vícekanálového zvuku hraje náhradní stereo stopa (jednou za titul).
  const fallbackRef = useRef(false)
  const reportError = useCallback(
    (code: PlaybackErrorRequest['code'], from: PlaybackMode) => {
      void reportPlaybackError({
        play_id: playId,
        movie_id: movieId,
        episode_id: episodeId,
        media_id: mediaId,
        client: client.client,
        client_version: client.version,
        mode: from,
        code,
      })
    },
    [client, episodeId, mediaId, movieId, playId],
  )

  // ---- ukládání pozice ----

  const save = useCallback(
    (opts: { keepalive?: boolean; completed?: boolean } = {}): Promise<void> => {
      const video = videoRef.current
      const current = pbRef.current
      if (!video || !current) return Promise.resolve()
      if (!started.current && !opts.completed) return Promise.resolve()
      const secs = meter.current.take()
      lastSave.current = Date.now()
      const duration = current.duration_sec || (Number.isFinite(video.duration) ? offsetRef.current + video.duration : undefined)
      return saveProgress(
        {
          movie_id: movieId,
          episode_id: episodeId,
          media_id: mediaId,
          // Dokud se na uloženou pozici neskočilo, video stojí na začátku –
          // uložila by se nula místo místa, kde divák skončil.
          position_sec: Math.max(0, seekTo.current ?? timeRef.current),
          duration_sec: duration,
          watched_seconds: secs,
          completed: opts.completed,
          device_id: deviceId(),
          ...playbackContext(
            playId,
            client.client,
            client.version,
            current,
            modeRef.current ? 'client_error' : fallbackRef.current ? 'audio_fallback' : 'server',
          ),
        },
        opts.keepalive,
      ).catch(() => {
        // Pozice se uloží při dalším pokusu; přehrávání kvůli tomu nepřerušujeme.
      })
    },
    [client, episodeId, mediaId, movieId, playId],
  )

  useEffect(() => {
    const onHide = () => {
      if (document.visibilityState === 'hidden') void save({ keepalive: true })
    }
    document.addEventListener('visibilitychange', onHide)
    window.addEventListener('pagehide', onHide)
    return () => {
      document.removeEventListener('visibilitychange', onHide)
      window.removeEventListener('pagehide', onHide)
      // Až po uložení, jinak by detail mohl načíst ještě starou pozici.
      void save({ keepalive: true }).finally(() => qc.invalidateQueries({ queryKey: ['sceniter'] }))
    }
  }, [qc, save])

  // ---- napojení zdroje (přímo / nativní HLS / hls.js) ----

  // Převod na serveru zmizel (úklid, restart serveru): nový token a nový
  // převod, pokračuje se od aktuální pozice.
  const refetchPlayback = playback.refetch
  const restart = useCallback(() => {
    seekTo.current = currentPosition()
    void refetchPlayback()
  }, [currentPosition, refetchPlayback])

  const escalate = useCallback(
    (from: PlaybackMode) => {
      // Vícekanálový zvuk mohl selhat sám: nejdřív stereo stopa stejného
      // jazyka ve stejném režimu, až potom dražší režim.
      const alt = !fallbackRef.current && pbRef.current ? stereoFallback(pbRef.current) : undefined
      if (alt !== undefined) {
        reportError('escalate', from)
        seekTo.current = currentPosition()
        void save()
        fallbackRef.current = true
        setAudio(alt)
        return
      }
      const nextMode = escalateMode(from, pbRef.current?.transcoding_available ?? false)
      if (!nextMode) {
        reportError('failed', from)
        setFailure(t('video.player.failed'))
        return
      }
      reportError('escalate', from)
      seekTo.current = currentPosition()
      // Odkoukaný čas dosavadního režimu se zapíše ještě pod ním.
      void save()
      setMode(nextMode)
    },
    [currentPosition, reportError, save, t],
  )

  const syncTimes = useCallback(() => {
    const video = videoRef.current
    if (!video || switchingRef.current) return
    const movieTime = offsetRef.current + video.currentTime
    timeRef.current = movieTime
    setCurrentTime(movieTime)
    setVideoDuration(Number.isFinite(video.duration) ? offsetRef.current + video.duration : 0)
    const end = seekableEnd(video)
    setAvailable(end > 0 ? offsetRef.current + end : 0)
  }, [])

  useEffect(() => {
    const video = videoRef.current
    if (!video || !pb) return
    let hls: HlsInstance | undefined
    let cancelled = false
    let stopUrl: string | undefined
    let keepalive: number | undefined
    let resumeTimer: number | undefined
    const ac = new AbortController()
    const explicitSeek = seekingRef.current
    const at = seekTo.current
    const wantSeek =
      at !== undefined && at > 0 && (explicitSeek ? at < (pb.duration_sec ?? Infinity) - 1 : shouldSeekTo(at, pb.duration_sec))
    if (!wantSeek) seekTo.current = undefined
    const growing = pb.hls && pb.mode !== 'transcode'
    const useHlsJs = pb.hls && !(profile === 'safari' && hasNativeHls(video))

    switchingRef.current = true
    setFailure(null)
    setBuffering(true)
    setResuming(wantSeek && !explicitSeek)
    setAvailable(0)

    const play = () => {
      void video.play().catch(() => {
        // Automatické přehrání může prohlížeč zakázat – uživatel klikne sám.
      })
    }
    let localTarget = wantSeek ? at : 0
    const onMeta = () => {
      if (cancelled) return
      if (wantSeek && Math.abs(video.currentTime - localTarget) > 0.5) {
        video.currentTime = localTarget
      }
      seekTo.current = undefined
      seekingRef.current = false
      started.current = true
      switchingRef.current = false
      setResuming(false)
      if (video.readyState >= 3) setBuffering(false)
      syncTimes()
      play()
    }
    const onError = () => {
      if (cancelled || hls) return
      escalate(pb.mode)
    }

    const attach = (srcUrl: string) => {
      if (cancelled) return
      video.addEventListener('loadedmetadata', onMeta, { once: true })
      video.addEventListener('error', onError)
      if (useHlsJs) {
        void import('hls.js/light').then(({ default: Hls }) => {
          if (cancelled) return
          if (!Hls.isSupported()) {
            video.src = srcUrl
            return
          }
          // Rostoucí playlist (EVENT bez ENDLIST) bere hls.js jako živé vysílání
          // a začal by u jeho konce – startPosition ho drží na cílovém místě.
          const h = new Hls({ maxBufferLength: 30, backBufferLength: 90, manifestLoadingMaxRetry: 2, startPosition: localTarget })
          hls = h
          let mediaRecovered = false
          let restarted = false
          h.on(Hls.Events.MANIFEST_PARSED, () => {
            stopUrl = stopUrl ?? stopUrlFromVariant(h.levels[0]?.uri)
          })
          h.on(Hls.Events.ERROR, (_e, data) => {
            if (!data.fatal) return
            const status = data.response?.code
            if (status === 503 && data.details === Hls.ErrorDetails.MANIFEST_LOAD_ERROR) {
              reportError('busy', pb.mode)
              setFailure(t('video.player.busy'))
              return
            }
            if (data.type === Hls.ErrorTypes.MEDIA_ERROR && !mediaRecovered) {
              mediaRecovered = true
              h.recoverMediaError()
              return
            }
            if (data.type === Hls.ErrorTypes.MEDIA_ERROR) {
              escalate(pb.mode)
              return
            }
            if (status === 404 && !restarted) {
              restarted = true
              restart()
              return
            }
            reportError('failed', pb.mode)
            setFailure(t('video.player.failed'))
          })
          h.loadSource(srcUrl)
          h.attachMedia(video)
        })
      } else {
        video.src = srcUrl
      }
    }

    if (!pb.hls) {
      offsetRef.current = 0
      setOffset(0)
      attach(pb.url)
    } else {
      // Přebalení a převod zvuku spustí server rovnou od cílového místa (?start=),
      // stejně tak plný převod pro hls.js (které rovnou žádá cílový segment).
      const passStart = wantSeek && (growing || useHlsJs)
      const masterUrl = passStart ? withStart(pb.url, at) : pb.url
      void (async () => {
        try {
          const res = await fetch(masterUrl, { signal: ac.signal })
          if (cancelled) return
          if (res.status === 503) {
            reportError('busy', pb.mode)
            setFailure(t('video.player.busy'))
            setResuming(false)
            setBuffering(false)
            return
          }
          if (res.status === 404) {
            restart()
            return
          }
          if (!res.ok) {
            escalate(pb.mode)
            return
          }
          const master = await res.text()
          if (cancelled) return
          const start = masterStart(master)
          const variant = variantUrlFromMaster(master, masterUrl)
          stopUrl = stopUrlFromVariant(variant)
          offsetRef.current = start
          setOffset(start)
          localTarget = wantSeek ? Math.max(0, at - start) : 0

          // S plným bufferem nebo v pauze přehrávač segmenty nežádá a server by
          // převod po době nečinnosti smazal – proto pravidelný keepalive.
          const keepUrl = keepaliveUrl(pb.url)
          keepalive = window.setInterval(() => {
            void fetch(keepUrl, { method: 'POST' })
              .then((r) => {
                if (r.status === 404 && !cancelled) restart()
              })
              .catch(() => {
                // Výpadek sítě – zkusí se při dalším tiku.
              })
          }, KEEPALIVE_MS)

          // U rostoucího playlistu (přebalení, převod zvuku) počkáme, než
          // ffmpeg zapíše cílové místo s rezervou – pak přehrávač rovnou hraje.
          if (growing && wantSeek && variant) {
            while (!cancelled) {
              const vres = await fetch(variant, { signal: ac.signal })
              if (cancelled) return
              if (vres.ok) {
                const info = hlsPlaylistInfo(await vres.text())
                if (info.ended || start + info.seconds >= at + RESUME_AHEAD) break
              } else if (vres.status === 404) {
                restart()
                return
              } else if (vres.status >= 500 && vres.status !== 503) {
                escalate(pb.mode)
                return
              }
              await new Promise<void>((resolve) => {
                resumeTimer = window.setTimeout(resolve, 400)
              })
            }
          }
          if (cancelled) return
          attach(masterUrl)
        } catch {
          if (cancelled || ac.signal.aborted) return
          escalate(pb.mode)
        }
      })()
    }

    return () => {
      cancelled = true
      ac.abort()
      window.clearInterval(keepalive)
      window.clearTimeout(resumeTimer)
      video.removeEventListener('loadedmetadata', onMeta)
      video.removeEventListener('error', onError)
      hls?.destroy()
      // Převod na serveru skončí hned, ne až po době nečinnosti.
      if (stopUrl) navigator.sendBeacon?.(stopUrl)
      video.removeAttribute('src')
      video.load()
    }
    // Objekt rozhodnutí se mění jen s novým zdrojem (jiná stopa, režim nebo
    // nový token po „Zkusit znovu“) a seekGen při skoku mimo hotovou část.
  }, [pb, seekGen, profile, escalate, reportError, restart, syncTimes, t])

  // ---- titulky ----

  // Když přebalení začíná na offset > 0, posuneme časy vybraných WebVTT
  // titulků o -offset do místní časové osy <video>.
  const selectedSub = pb?.subtitles.find((s) => s.key === subtitleKey)
  const [shiftedSub, setShiftedSub] = useState<{ key: string; offset: number; url: string } | null>(null)
  useEffect(() => {
    if (!(offset > 0) || !selectedSub) return
    const ac = new AbortController()
    let blobUrl: string | undefined
    void fetch(selectedSub.url, { signal: ac.signal })
      .then((r) => (r.ok ? r.text() : Promise.reject(new Error(`subtitle ${r.status}`))))
      .then((text) => {
        if (ac.signal.aborted) return
        blobUrl = URL.createObjectURL(new Blob([shiftVtt(text, offset)], { type: 'text/vtt;charset=utf-8' }))
        setShiftedSub({ key: selectedSub.key, offset, url: blobUrl })
      })
      .catch(() => {
        if (!ac.signal.aborted) setShiftedSub(null)
      })
    return () => {
      ac.abort()
      if (blobUrl) URL.revokeObjectURL(blobUrl)
    }
  }, [offset, selectedSub])

  useEffect(() => {
    const video = videoRef.current
    if (!video) return
    for (const track of Array.from(video.textTracks)) {
      track.mode = track.id === subtitleKey ? 'showing' : 'disabled'
    }
  }, [subtitleKey, pb?.url, shiftedSub?.url])

  // ---- ovládání a stav ----

  const [paused, setPaused] = useState(true)
  const [volume, setVolume] = useState(1)
  const [muted, setMuted] = useState(false)
  const [fullscreen, setFullscreen] = useState(false)
  const [scrubbing, setScrubbing] = useState(false)
  const [openMenu, setOpenMenu] = useState<string | null>(null)
  // Každá aktivita (pohyb myši, klepnutí na tlačítko) odkládá schování lišt.
  const [activity, setActivity] = useState(0)
  const lastActivity = useRef(0)
  const [skipBadge, setSkipBadge] = useState<{ side: 'left' | 'right'; seconds: number; id: number } | null>(null)

  const duration = pb?.duration_sec || videoDuration

  const bump = useCallback(() => {
    const now = Date.now()
    if (now - lastActivity.current < 500) return
    lastActivity.current = now
    setActivity((n) => n + 1)
  }, [])
  const showChrome = useCallback(() => {
    setChrome(true)
    bump()
  }, [bump])

  useEffect(() => {
    if (!chrome || paused || scrubbing || openMenu) return
    const timer = window.setTimeout(() => setChrome(false), 3000)
    return () => window.clearTimeout(timer)
  }, [chrome, paused, scrubbing, openMenu, activity])

  useEffect(() => {
    if (countdown === null) return
    const timer = window.setTimeout(() => {
      if (countdown <= 1) {
        setCountdown(null)
        next?.onPlay()
      } else {
        setCountdown(countdown - 1)
      }
    }, 1000)
    return () => window.clearTimeout(timer)
  }, [countdown, next])

  useEffect(() => {
    if (!skipBadge) return
    const timer = window.setTimeout(() => setSkipBadge(null), 700)
    return () => window.clearTimeout(timer)
  }, [skipBadge])

  useEffect(() => {
    const onChange = () => {
      const active = Boolean(document.fullscreenElement ?? (document as WebkitDocument).webkitFullscreenElement)
      setFullscreen(active)
      if (!active) (screen.orientation as ScreenOrientation & { unlock?: () => void } | undefined)?.unlock?.()
    }
    document.addEventListener('fullscreenchange', onChange)
    document.addEventListener('webkitfullscreenchange', onChange)
    return () => {
      document.removeEventListener('fullscreenchange', onChange)
      document.removeEventListener('webkitfullscreenchange', onChange)
    }
  }, [])

  function onTimeUpdate() {
    const video = videoRef.current
    if (!video || switchingRef.current) return
    syncTimes()
    meter.current.tick(timeRef.current, !video.paused)
    if (Date.now() - lastSave.current > SAVE_INTERVAL_MS) void save()
  }

  const togglePlay = useCallback(() => {
    const video = videoRef.current
    if (!video || !pbRef.current) return
    if (video.paused) {
      void video.play().catch(() => undefined)
    } else {
      video.pause()
    }
  }, [])

  const seek = useCallback((sec: number) => {
    const video = videoRef.current
    if (!video) return
    const cur = pbRef.current
    const end = seekableEnd(video)
    const readyEnd = end > 0 ? offsetRef.current + end : 0
    const total = cur?.duration_sec || (Number.isFinite(video.duration) ? offsetRef.current + video.duration : readyEnd)
    const max = total > 1 ? total - 1 : Math.max(0, total)
    const target = Math.min(Math.max(0, sec), max)
    meter.current.reset()
    timeRef.current = target
    setCurrentTime(target)
    const growing = Boolean(cur?.hls && cur.mode !== 'transcode')
    const outsideReady =
      growing &&
      (target < offsetRef.current || (readyEnd < total - 2 && (readyEnd <= 0 || target > readyEnd - 2)))
    if (outsideReady) {
      // Skok mimo už hotovou část přebalení: převod na serveru znovu od cíle.
      seekTo.current = target
      seekingRef.current = true
      switchingRef.current = true
      video.pause()
      setSeekGen((g) => g + 1)
      return
    }
    if (switchingRef.current) {
      seekTo.current = target
      seekingRef.current = true
      return
    }
    video.currentTime = Math.max(0, target - offsetRef.current)
  }, [])

  const skip = useCallback(
    (delta: number) => {
      if (!videoRef.current) return
      seek((seekTo.current ?? timeRef.current) + delta)
    },
    [seek],
  )

  // Odchod z přehrávače: celá obrazovka je na celém dokumentu, stránka, na
  // kterou se vrací, by v ní jinak zůstala.
  const leave = useCallback(() => {
    const doc = document as WebkitDocument
    if (doc.fullscreenElement) void doc.exitFullscreen?.().catch(() => undefined)
    else if (doc.webkitFullscreenElement) doc.webkitExitFullscreen?.()
    onBack()
  }, [onBack])

  const toggleFullscreen = useCallback(() => {
    const doc = document as WebkitDocument
    if (doc.fullscreenElement || doc.webkitFullscreenElement) {
      if (doc.exitFullscreen) void doc.exitFullscreen().catch(() => undefined)
      else doc.webkitExitFullscreen?.()
      return
    }
    // Celý dokument, ne jen přehrávač: nabídky se vykreslují do body a jinak
    // by v celé obrazovce nebyly vidět. Přehrávač stejně zabírá celé okno.
    const root = document.documentElement as WebkitElement
    const video = videoRef.current as WebkitVideo | null
    if (root.requestFullscreen) {
      void root
        .requestFullscreen()
        .then(() => {
          if (video && video.videoWidth >= video.videoHeight) {
            const orientation = screen.orientation as ScreenOrientation & { lock?: (o: string) => Promise<void> }
            void orientation.lock?.('landscape').catch(() => undefined)
          }
        })
        .catch(() => undefined)
    } else if (root.webkitRequestFullscreen) {
      root.webkitRequestFullscreen()
    } else {
      // iPhone: celou obrazovku umí jen systémový přehrávač.
      video?.webkitEnterFullscreen?.()
    }
  }, [])

  const toggleMute = useCallback(() => {
    const video = videoRef.current
    if (!video) return
    video.muted = !video.muted
    if (!video.muted && video.volume === 0) video.volume = 1
  }, [])

  // ---- gesta na ploše videa ----
  // Dotyk: klepnutí ukáže/schová lišty, dvojí klepnutí vlevo/vpravo skočí
  // o 10 s (další rychlá klepnutí přidávají). Myš: klik pauza, dvojklik celá obrazovka.

  const lastTap = useRef<{ time: number; side: 'left' | 'right'; chained: boolean } | null>(null)
  const singleTapTimer = useRef<number | undefined>(undefined)
  const lastPointer = useRef<string>('mouse')
  useEffect(() => () => window.clearTimeout(singleTapTimer.current), [])

  function onSurfacePointerUp(e: React.PointerEvent<HTMLDivElement>) {
    lastPointer.current = e.pointerType
    if (e.pointerType !== 'touch') {
      if (e.button === 0) {
        togglePlay()
        showChrome()
      }
      return
    }
    const rect = e.currentTarget.getBoundingClientRect()
    const side = e.clientX - rect.left < rect.width / 2 ? 'left' : 'right'
    const now = Date.now()
    const prev = lastTap.current
    if (prev && now - prev.time < 300 && prev.side === side && pbRef.current) {
      window.clearTimeout(singleTapTimer.current)
      skip(side === 'left' ? -10 : 10)
      setSkipBadge((b) => ({
        side,
        seconds: b && b.side === side && prev.chained ? b.seconds + 10 : 10,
        id: now,
      }))
      lastTap.current = { time: now, side, chained: true }
      return
    }
    lastTap.current = { time: now, side, chained: false }
    window.clearTimeout(singleTapTimer.current)
    singleTapTimer.current = window.setTimeout(() => {
      setChrome((c) => !c)
      bump()
    }, 250)
  }

  function onKeyDown(e: React.KeyboardEvent) {
    const video = videoRef.current
    const target = e.target as HTMLElement
    // Klávesy z nabídek (portál) a posuvníku si obslouží samy.
    if (!video || target instanceof HTMLInputElement || !containerRef.current?.contains(target)) return
    if (target.getAttribute('role') === 'slider' && e.key.startsWith('Arrow')) return
    switch (e.key) {
      case ' ':
        if (target instanceof HTMLButtonElement) break
        e.preventDefault()
        togglePlay()
        break
      case 'k':
        togglePlay()
        break
      case 'ArrowLeft':
        skip(-10)
        break
      case 'ArrowRight':
        skip(10)
        break
      case 'f':
        toggleFullscreen()
        break
      case 'm':
        toggleMute()
        break
      case 'Escape':
        if (!document.fullscreenElement) onBack()
        break
    }
    showChrome()
  }

  const audioTracks = pb?.audio ?? []
  const error = failure ?? (playback.isError ? playback.error.message : null)
  const loading = (!pb || resuming || buffering) && !error
  // Skryté lišty nesmí chytat dotyky – první klepnutí je jen ukáže.
  const live = chrome ? 'pointer-events-auto' : 'pointer-events-none'
  const menu = (name: string) => ({
    onOpenChange: (open: boolean) => setOpenMenu((cur) => (open ? name : cur === name ? null : cur)),
  })
  const iconButton = 'size-11 text-white hover:bg-white/15 hover:text-white'
  const roundButton =
    'flex items-center justify-center rounded-full text-white transition hover:bg-white/15 focus-visible:ring-4 focus-visible:ring-white/40 focus-visible:outline-hidden active:scale-95 disabled:opacity-40'

  return (
    <div
      ref={containerRef}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      onPointerMove={(e) => {
        if (e.pointerType === 'mouse') showChrome()
      }}
      onPointerDownCapture={() => {
        if (chrome) bump()
      }}
      className={cn('fixed inset-0 z-50 overflow-hidden bg-black text-white outline-none select-none', aspect && 'flex items-center justify-center', !chrome && 'cursor-none')}
      // Fokus hned po otevření, ať fungují klávesové zkratky.
      autoFocus
    >
      <video
        ref={videoRef}
        className={cn('sceniter-video', !aspect && 'size-full')}
        style={aspect ? aspectStyle(aspect) : undefined}
        playsInline
        crossOrigin="anonymous"
        onTimeUpdate={onTimeUpdate}
        onLoadStart={() => setBuffering(true)}
        onDurationChange={syncTimes}
        onProgress={syncTimes}
        onLoadedMetadata={syncTimes}
        onSeeking={() => meter.current.reset()}
        onWaiting={() => setBuffering(true)}
        onPlaying={() => {
          if (!switchingRef.current) setBuffering(false)
        }}
        onCanPlay={() => {
          if (!switchingRef.current) setBuffering(false)
        }}
        onSeeked={() => {
          if (!switchingRef.current) setBuffering(false)
        }}
        onPlay={() => setPaused(false)}
        onVolumeChange={(e) => {
          setVolume(e.currentTarget.volume)
          setMuted(e.currentTarget.muted)
        }}
        onPause={() => {
          if (switchingRef.current) return
          setPaused(true)
          void save()
          setChrome(true)
        }}
        onEnded={() => {
          if (switchingRef.current) return
          setPaused(true)
          const saved = save({ completed: true })
          // Další díl se spustí po odpočtu; jinak přehrávání končí a vrací
          // se, odkud bylo spuštěno – až po uložení, ať tam je titul už
          // zhlédnutý.
          if (next) setCountdown(NEXT_COUNTDOWN)
          else void saved.catch(() => undefined).finally(leave)
        }}
      >
        {offset > 0
          ? selectedSub && shiftedSub?.key === selectedSub.key && shiftedSub.offset === offset
            ? (
              <track
                key={`${selectedSub.key}-${shiftedSub.url}`}
                id={selectedSub.key}
                kind="subtitles"
                src={shiftedSub.url}
                srcLang={selectedSub.language ?? undefined}
                label={[languageName(selectedSub.language) ?? selectedSub.key, selectedSub.title, selectedSub.forced ? t('video.detail.forced') : null].filter(Boolean).join(' · ')}
                default
              />
            )
            : null
          : (pb?.subtitles ?? []).map((s) => (
              <track
                key={s.key + pb!.url}
                id={s.key}
                kind="subtitles"
                src={s.url}
                srcLang={s.language ?? undefined}
                label={[languageName(s.language) ?? s.key, s.title, s.forced ? t('video.detail.forced') : null].filter(Boolean).join(' · ')}
              />
            ))}
      </video>

      {/* Plocha pro gesta – pod lištami, nad videem. */}
      <div
        className="absolute inset-0 touch-manipulation"
        onPointerUp={onSurfacePointerUp}
        onDoubleClick={() => {
          if (lastPointer.current !== 'touch') toggleFullscreen()
        }}
      />

      {skipBadge ? (
        <div
          key={skipBadge.id}
          className={cn(
            'pointer-events-none absolute top-1/2 flex -translate-y-1/2 items-center gap-1.5 rounded-full bg-black/50 px-4 py-2 text-sm font-semibold backdrop-blur-sm',
            skipBadge.side === 'left' ? 'left-[12%]' : 'right-[12%]',
          )}
        >
          {skipBadge.side === 'left' ? <RotateCcwIcon className="size-4" /> : null}
          {skipBadge.side === 'left' ? '−' : '+'}
          {skipBadge.seconds} s
          {skipBadge.side === 'right' ? <RotateCwIcon className="size-4" /> : null}
        </div>
      ) : null}

      {/* Horní lišta: zpět, název, stopy, hlasitost, celá obrazovka. */}
      <div
        className={cn(
          'pointer-events-none absolute inset-x-0 top-0 flex flex-wrap items-start gap-x-3 gap-y-1 bg-gradient-to-b from-black/80 to-transparent px-3 pt-[max(0.75rem,env(safe-area-inset-top))] pb-16 transition-opacity duration-300 sm:flex-nowrap sm:px-4',
          chrome ? 'opacity-100' : 'opacity-0',
        )}
      >
        <Button variant="ghost" size="icon-lg" onClick={leave} className={cn(iconButton, live)} aria-label={t('video.player.back')}>
          <ArrowLeftIcon className="size-6" />
        </Button>
        <div className="order-last min-w-0 basis-full px-1 sm:order-none sm:basis-auto sm:flex-1 sm:px-0 sm:pt-1.5">
          <p className="font-heading truncate text-lg font-semibold">{title}</p>
          {subtitle ? <p className="truncate text-sm text-white/70">{subtitle}</p> : null}
        </div>

        <div className={cn('ml-auto flex items-center gap-1 sm:ml-0 sm:gap-2', live)}>
          {/* Hlasitost jen u myši – telefony mají tlačítka, iOS ji stejně ignoruje. */}
          <div className="hidden items-center gap-1 [@media(hover:hover)_and_(pointer:fine)]:flex">
            <Button variant="ghost" size="icon-lg" onClick={toggleMute} className={iconButton} aria-label={t(muted || volume === 0 ? 'video.player.unmute' : 'video.player.mute')} title={t(muted || volume === 0 ? 'video.player.unmute' : 'video.player.mute')}>
              {muted || volume === 0 ? <VolumeXIcon className="size-6" /> : <Volume2Icon className="size-6" />}
            </Button>
            <PlayerVolume
              value={muted ? 0 : volume}
              onChange={(v) => {
                const video = videoRef.current
                if (!video) return
                video.volume = v
                video.muted = v === 0
              }}
            />
          </div>

          {audioTracks.length > 1 ? (
            <DropdownMenu {...menu('audio')}>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-lg" className={iconButton} aria-label={t('video.player.audio')} title={t('video.player.audio')}>
                  <AudioLinesIcon className="size-6" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{t('video.player.audio')}</DropdownMenuLabel>
                <DropdownMenuRadioGroup
                  value={String(pb?.audio_index ?? '')}
                  onValueChange={(v) => {
                    seekTo.current = currentPosition()
                    // Odkoukaný čas se zapíše ještě pod dosavadní stopou.
                    void save()
                    const index = Number(v)
                    rememberAudioLanguage(audioTracks.find((s) => s.index === index)?.language)
                    setAudio(index)
                  }}
                >
                  {audioTracks.map((s) => (
                    <DropdownMenuRadioItem key={s.index} value={String(s.index)}>
                      {trackLabel(s)}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}

          {(pb?.subtitles ?? []).length > 0 ? (
            <DropdownMenu {...menu('subtitles')}>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-lg" className={cn(iconButton, subtitleKey && 'bg-white/15')} aria-label={t('video.player.subtitles')} title={t('video.player.subtitles')}>
                  <CaptionsIcon className="size-6" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{t('video.player.subtitles')}</DropdownMenuLabel>
                <DropdownMenuRadioGroup value={subtitleKey} onValueChange={setSubtitleKey}>
                  <DropdownMenuRadioItem value="">{t('video.player.subtitlesOff')}</DropdownMenuRadioItem>
                  {pb!.subtitles.map((s) => (
                    <DropdownMenuRadioItem key={s.key} value={s.key}>
                      {[languageName(s.language) ?? t('video.detail.unknownTrack', { index: s.key }), s.title, s.forced ? t('video.detail.forced') : null]
                        .filter(Boolean)
                        .join(' · ')}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
                {pb!.unsupported_subtitles.length > 0 ? (
                  <p className="max-w-56 px-2 py-1.5 text-xs text-muted-foreground">{t('video.player.unsupportedSubtitles')}</p>
                ) : null}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}

          {pb ? (
            <DropdownMenu {...menu('aspect')}>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-lg" className={cn(iconButton, aspect && 'bg-white/15')} aria-label={t('video.player.aspect')} title={t('video.player.aspect')}>
                  <RatioIcon className="size-6" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{t('video.player.aspect')}</DropdownMenuLabel>
                <DropdownMenuRadioGroup value={aspect ?? 'auto'} onValueChange={(v) => changeAspect(v === 'auto' ? null : (v as AspectRatio))}>
                  <DropdownMenuRadioItem value="auto">{t('video.player.aspectAuto')}</DropdownMenuRadioItem>
                  {ASPECTS.map((r) => (
                    <DropdownMenuRadioItem key={r} value={r}>
                      {r}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
                <p className="max-w-56 px-2 py-1.5 text-xs text-muted-foreground">{t('video.player.aspectHint')}</p>
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}

          {pb ? (
            <DropdownMenu {...menu('info')}>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-lg" className={iconButton} aria-label={t('video.player.info')} title={t('video.player.info')}>
                  <InfoIcon className="size-6" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="max-w-72">
                <DropdownMenuLabel>{t(`video.player.mode.${pb.mode}`)}</DropdownMenuLabel>
                {pb.reasons.map((r) => (
                  <p key={r} className="px-2 pb-1 text-xs text-muted-foreground">
                    {r}
                  </p>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}

          <Button
            variant="ghost"
            size="icon-lg"
            onClick={toggleFullscreen}
            className={iconButton}
            aria-label={t(fullscreen ? 'video.player.exitFullscreen' : 'video.player.fullscreen')}
            title={t(fullscreen ? 'video.player.exitFullscreen' : 'video.player.fullscreen')}
          >
            {fullscreen ? <MinimizeIcon className="size-6" /> : <MaximizeIcon className="size-6" />}
          </Button>
        </div>
      </div>

      {/* Střed: zpět 10 s, přehrát/pauza (nebo točítko), vpřed 10 s. */}
      {!error ? (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center gap-8 sm:gap-14">
          <button
            type="button"
            onClick={() => skip(-10)}
            disabled={!pb}
            className={cn(roundButton, 'size-14 transition-opacity duration-300', chrome ? 'opacity-100' : 'opacity-0', live)}
            aria-label={t('video.player.skipBack')}
            title={t('video.player.skipBack')}
          >
            <RotateCcwIcon className="size-8" />
          </button>

          <div className="relative flex size-18 items-center justify-center">
            {loading ? (
              <>
                <LoaderIcon className="size-12 animate-spin opacity-90" />
                {!pb || resuming ? (
                  <p className="absolute top-full mt-3 w-64 text-center text-sm text-white/70">{t(resuming ? 'video.player.resuming' : 'video.player.loading')}</p>
                ) : null}
              </>
            ) : (
              <button
                type="button"
                onClick={togglePlay}
                className={cn(roundButton, 'size-18 bg-white/15 backdrop-blur-sm transition-opacity duration-300 hover:bg-white/25', chrome ? 'opacity-100' : 'opacity-0', live)}
                aria-label={t(paused ? 'video.player.play' : 'video.player.pause')}
                title={t(paused ? 'video.player.play' : 'video.player.pause')}
              >
                {paused ? <PlayIcon className="ml-1 size-9 fill-current" /> : <PauseIcon className="size-9 fill-current" />}
              </button>
            )}
          </div>

          <button
            type="button"
            onClick={() => skip(10)}
            disabled={!pb}
            className={cn(roundButton, 'size-14 transition-opacity duration-300', chrome ? 'opacity-100' : 'opacity-0', live)}
            aria-label={t('video.player.skipForward')}
            title={t('video.player.skipForward')}
          >
            <RotateCwIcon className="size-8" />
          </button>
        </div>
      ) : null}

      {/* Spodní lišta: jen časy a posuvník, žádná tlačítka, která by šla trefit omylem. */}
      <div
        className={cn(
          'pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/80 to-transparent px-4 pt-16 pb-[max(2rem,calc(env(safe-area-inset-bottom)+1rem))] transition-opacity duration-300 sm:px-6 sm:pb-12',
          chrome ? 'opacity-100' : 'opacity-0',
        )}
      >
        <div className={live}>
          <PlayerSeekBar position={currentTime} duration={duration} available={available} readyFrom={offset} onSeek={seek} onScrubChange={setScrubbing} />
        </div>
      </div>

      {error ? (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-4 bg-black/70 p-6 text-center">
          <p className="max-w-md text-lg">{error}</p>
          <div className="flex gap-2">
            <Button
              onClick={() => {
                setFailure(null)
                seekTo.current = currentPosition()
                void playback.refetch()
              }}
            >
              {t('video.player.retry')}
            </Button>
            <Button variant="outline" onClick={leave} className="text-foreground">
              {t('video.player.back')}
            </Button>
          </div>
        </div>
      ) : null}

      {countdown !== null && next ? (
        <div className="glass-strong absolute inset-x-4 bottom-32 flex flex-wrap items-center gap-3 rounded-2xl p-3 text-foreground shadow-glass-lg ring-1 ring-glass-edge sm:inset-x-auto sm:right-6">
          <div className="min-w-0 flex-1">
            <p className="text-xs text-muted-foreground">{t('video.player.nextIn', { seconds: countdown })}</p>
            <p className="max-w-64 truncate font-medium">{next.label}</p>
          </div>
          <Button size="lg" onClick={() => next.onPlay()}>
            <SkipForwardIcon />
            {t('video.player.nextEpisode')}
          </Button>
          <Button size="lg" variant="outline" onClick={() => setCountdown(null)}>
            {t('video.player.cancel')}
          </Button>
        </div>
      ) : null}
    </div>
  )
}

type WebkitDocument = Document & { webkitFullscreenElement?: Element | null; webkitExitFullscreen?: () => void }
type WebkitElement = HTMLElement & { webkitRequestFullscreen?: () => void }
type WebkitVideo = HTMLVideoElement & { webkitEnterFullscreen?: () => void }
