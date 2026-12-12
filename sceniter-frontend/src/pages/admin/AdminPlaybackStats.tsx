import { MonitorPlayIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import {
  episodeCode,
  formatDuration,
  type PlaybackClientStats,
  type PlaybackFile,
  type PlaybackModeSeconds,
} from 'sceniter-shared'
import { EmptyState } from 'core-web/src/components/EmptyState'
import { ErrorState } from 'core-web/src/components/ErrorState'
import { LoadingList } from 'core-web/src/components/LoadingList'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'core-web/src/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'core-web/src/components/ui/table'
import { useAdminLibraries, useAdminPlaybackStats } from '@/api/hooks'

/** Nabízená období; server přijme 1–365 dní. */
const PERIODS = [30, 90, 365] as const
const DEFAULT_PERIOD = 30
const ALL_LIBRARIES = 'all'

/** Režimy od nejlevnějšího, s barvou pruhu. */
const MODES: { key: keyof PlaybackModeSeconds; className: string }[] = [
  { key: 'direct', className: 'bg-emerald-500' },
  { key: 'remux', className: 'bg-sky-500' },
  { key: 'transcode_audio', className: 'bg-amber-500' },
  { key: 'transcode', className: 'bg-rose-500' },
  { key: 'unknown', className: 'bg-muted-foreground/40' },
]

function duration(seconds: number): string {
  return seconds > 0 ? formatDuration(seconds) : '–'
}

function percent(part: number, whole: number): string {
  return whole > 0 ? `${Math.round((part / whole) * 100)} %` : '–'
}

/**
 * Karta Zařízení ve Sledování: na čem se přehrává, v jakém režimu a které
 * soubory server nejvíc převádí. Doba sledování není čas procesoru.
 */
export function AdminPlaybackStats() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const days = (PERIODS as readonly number[]).includes(Number(searchParams.get('days')))
    ? Number(searchParams.get('days'))
    : DEFAULT_PERIOD
  const library = searchParams.get('library') ?? ''
  const libraries = useAdminLibraries()
  const stats = useAdminPlaybackStats(days, library)

  const setParam = (key: string, value: string, fallback: string) =>
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value === fallback) next.delete(key)
        else next.set(key, value)
        return next
      },
      { replace: true },
    )

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Select value={String(days)} onValueChange={(v) => setParam('days', v, String(DEFAULT_PERIOD))}>
          <SelectTrigger className="w-48" aria-label={t('video.admin.watching.period')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {PERIODS.map((p) => (
              <SelectItem key={p} value={String(p)}>
                {t(`video.admin.watching.periods.d${p}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select
          value={library || ALL_LIBRARIES}
          onValueChange={(v) => setParam('library', v === ALL_LIBRARIES ? '' : v, '')}
        >
          <SelectTrigger className="w-56" aria-label={t('video.admin.playback.library')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_LIBRARIES}>{t('video.admin.playback.allLibraries')}</SelectItem>
            {(libraries.data ?? []).map((l) => (
              <SelectItem key={l.id} value={l.id}>
                {l.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      {stats.isPending ? (
        <LoadingList count={4} />
      ) : stats.error ? (
        <ErrorState error={stats.error} onRetry={() => void stats.refetch()} />
      ) : stats.data.clients.length === 0 ? (
        <>
          <EmptyState title={t('video.admin.playback.empty')} icon={MonitorPlayIcon} />
          <p className="text-sm text-muted-foreground">{t('video.admin.playback.note')}</p>
        </>
      ) : (
        <>
          <ModeLegend />
          <div className="rounded-xl border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('video.admin.playback.client')}</TableHead>
                  <TableHead className="w-24 text-right">{t('video.admin.playback.plays')}</TableHead>
                  <TableHead className="w-28 text-right">{t('video.admin.playback.watched')}</TableHead>
                  <TableHead className="min-w-48">{t('video.admin.playback.modeSplit')}</TableHead>
                  <TableHead className="w-28 text-right">{t('video.admin.playback.videoTranscode')}</TableHead>
                  <TableHead className="w-28 text-right">{t('video.admin.playback.afterError')}</TableHead>
                  <TableHead className="w-28 text-right">{t('video.admin.playback.failedStarts')}</TableHead>
                  <TableHead className="w-32 text-right">{t('video.admin.playback.surround')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {stats.data.clients.map((c) => (
                  <ClientRow key={c.client} stats={c} />
                ))}
                {stats.data.clients.length > 1 ? <ClientRow stats={stats.data.total} total /> : null}
              </TableBody>
            </Table>
          </div>
          <p className="text-sm text-muted-foreground">{t('video.admin.playback.note')}</p>

          <h3 className="pt-2 font-heading text-lg font-semibold">{t('video.admin.playback.files')}</h3>
          {stats.data.files.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('video.admin.playback.noFiles')}</p>
          ) : (
            <>
              <div className="rounded-xl border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('video.admin.playback.title')}</TableHead>
                      <TableHead className="w-28 text-right">{t('video.admin.playback.modes.transcode')}</TableHead>
                      <TableHead className="w-28 text-right">
                        {t('video.admin.playback.modes.transcode_audio')}
                      </TableHead>
                      <TableHead className="w-28 text-right">{t('video.admin.playback.modes.remux')}</TableHead>
                      <TableHead className="w-20 text-right">{t('video.admin.playback.plays')}</TableHead>
                      <TableHead className="w-40">{t('video.admin.playback.clients')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {stats.data.files.map((f) => (
                      <FileRow key={f.media_id} file={f} />
                    ))}
                  </TableBody>
                </Table>
              </div>
              <p className="text-sm text-muted-foreground">{t('video.admin.playback.filesNote')}</p>
            </>
          )}
        </>
      )}
    </div>
  )
}

function ModeLegend() {
  const { t } = useTranslation()
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
      {MODES.map((m) => (
        <li key={m.key} className="flex items-center gap-1.5">
          <span className={`inline-block size-2.5 rounded-sm ${m.className}`} aria-hidden />
          {t(`video.admin.playback.modes.${m.key}`)}
        </li>
      ))}
    </ul>
  )
}

function ClientRow({ stats, total = false }: { stats: PlaybackClientStats; total?: boolean }) {
  const { t } = useTranslation()
  const label = t(`video.admin.playback.clientNames.${stats.client}`)
  const split = MODES.filter((m) => stats.modes[m.key] > 0)
    .map((m) => `${t(`video.admin.playback.modes.${m.key}`)} ${percent(stats.modes[m.key], stats.seconds)}`)
    .join(', ')
  return (
    <TableRow className={total ? 'font-medium' : undefined}>
      <TableCell>{label}</TableCell>
      <TableCell className="text-right tabular-nums">{stats.plays}</TableCell>
      <TableCell className="text-right tabular-nums">{duration(stats.seconds)}</TableCell>
      <TableCell>
        <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-muted" role="img" aria-label={split}>
          {MODES.map((m) =>
            stats.modes[m.key] > 0 ? (
              <div
                key={m.key}
                className={m.className}
                style={{ width: `${(stats.modes[m.key] / Math.max(stats.seconds, 1)) * 100}%` }}
                title={`${t(`video.admin.playback.modes.${m.key}`)}: ${duration(stats.modes[m.key])}`}
              />
            ) : null,
          )}
        </div>
      </TableCell>
      <TableCell className="text-right tabular-nums">{percent(stats.modes.transcode, stats.seconds)}</TableCell>
      <TableCell className="text-right tabular-nums">
        {stats.escalated_plays > 0
          ? t('video.admin.playback.afterErrorValue', {
              plays: stats.escalated_plays,
              duration: duration(stats.after_error_seconds),
            })
          : '–'}
      </TableCell>
      <TableCell className="text-right tabular-nums">{stats.failed_starts || '–'}</TableCell>
      <TableCell className="text-right tabular-nums">
        {stats.surround_available_seconds > 0
          ? percent(stats.surround_delivered_seconds, stats.surround_available_seconds)
          : '–'}
      </TableCell>
    </TableRow>
  )
}

function FileRow({ file }: { file: PlaybackFile }) {
  const { t } = useTranslation()
  const link = file.kind === 'movie' ? (file.movie_id ? `/movies/${file.movie_id}` : undefined) : file.show_id ? `/shows/${file.show_id}` : undefined
  const label =
    file.kind === 'movie'
      ? file.year
        ? `${file.title} (${file.year})`
        : file.title
      : file.season != null && file.episode != null
        ? `${file.title} · ${episodeCode(file.season, file.episode)}`
        : file.title
  return (
    <TableRow className="align-top">
      <TableCell>
        {link ? (
          <Link to={link} className="font-medium text-primary underline-offset-4 hover:underline">
            {label || t('video.admin.watching.unknownTitle')}
          </Link>
        ) : (
          <span className="font-medium">{label || t('video.admin.watching.unknownTitle')}</span>
        )}
        <p className="break-all text-xs text-muted-foreground">{file.file_path}</p>
      </TableCell>
      <TableCell className="text-right tabular-nums">{duration(file.transcode_seconds)}</TableCell>
      <TableCell className="text-right tabular-nums">{duration(file.transcode_audio_seconds)}</TableCell>
      <TableCell className="text-right tabular-nums">{duration(file.remux_seconds)}</TableCell>
      <TableCell className="text-right tabular-nums">{file.plays}</TableCell>
      <TableCell className="text-sm text-muted-foreground">
        {file.clients.map((c) => t(`video.admin.playback.clientNames.${c}`, { defaultValue: c })).join(', ')}
      </TableCell>
    </TableRow>
  )
}
