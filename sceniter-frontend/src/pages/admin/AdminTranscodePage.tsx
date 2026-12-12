import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { toast } from 'sonner'
import { episodeCode, formatDateTime, languageCode, languageName, type TranscodeSession } from 'sceniter-shared'
import { EmptyState } from 'core-web/src/components/EmptyState'
import { ErrorState } from 'core-web/src/components/ErrorState'
import { Button } from 'core-web/src/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'core-web/src/components/ui/table'
import { useAdminAction, useAdminTranscodes } from '@/api/hooks'

const linkClass = 'font-medium text-primary underline-offset-4 hover:underline'

/** Co se převádí: film s rokem, nebo seriál s kódem a názvem dílu. */
function TitleCell({ title }: { title: TranscodeSession['title'] }) {
  const { t } = useTranslation()
  if (title?.show_id && title.show_title) {
    const code = title.season !== undefined && title.episode !== undefined ? episodeCode(title.season, title.episode) : null
    return (
      <>
        <Link to={`/shows/${title.show_id}`} className={linkClass}>
          {title.show_title}
        </Link>
        <p className="text-xs text-muted-foreground">{[code, title.episode_title].filter(Boolean).join(' · ')}</p>
      </>
    )
  }
  if (title?.movie_id && title.movie_title) {
    return (
      <>
        <Link to={`/movies/${title.movie_id}`} className={linkClass}>
          {title.movie_title}
        </Link>
        {title.movie_year ? <p className="text-xs text-muted-foreground">{title.movie_year}</p> : null}
      </>
    )
  }
  return <span className="text-muted-foreground">{t('video.admin.transcode.unknownTitle')}</span>
}

function codecName(codec?: string) {
  switch (codec) {
    case 'h264': return 'H.264'
    case 'hevc': return 'HEVC'
    case 'ac3': return 'AC-3'
    case 'eac3': return 'E-AC-3'
    default: return codec?.toUpperCase()
  }
}

function ConversionCell({ session }: { session: TranscodeSession }) {
  const { t } = useTranslation()
  const { mode, source, target_height, running, error } = session
  const audio = source?.audio
  const encodeVideo = mode === 'transcode'
  // audio_out chybí u staršího serveru: převod zvuku i obrazu tehdy dělal vždy AAC.
  const audioOut = session.audio_out ?? (encodeVideo || mode === 'transcode_audio' ? 'aac' : 'copy')
  const encodeAudio = !source?.no_audio && audioOut !== 'copy'
  const label = encodeVideo
    ? encodeAudio ? t('video.admin.transcode.videoAudio') : t('video.admin.transcode.videoOnly')
    : encodeAudio ? t('video.admin.transcode.audioOnly') : t('video.admin.transcode.remux')
  const container = source?.container === 'matroska' ? 'MKV' : source?.container?.toUpperCase()
  const unknown = t('video.admin.transcode.unknown')
  const copy = t('video.admin.transcode.copy')
  const videoInput = [codecName(source?.video_codec) || unknown,
    source?.width && source.height ? `${source.width}×${source.height}` : null].filter(Boolean).join(' ')
  const audioInput = [
    languageName(languageCode(audio?.language)),
    codecName(audio?.codec) || unknown,
    audio?.channels ? t('video.detail.channels', { count: audio.channels }) : null,
  ].filter(Boolean).join(' · ')

  return (
    <div className="space-y-1 text-xs">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm font-medium">{label}</span>
        <span className={error ? 'text-destructive' : running ? 'text-primary' : 'text-muted-foreground'}>
          {error ? t('video.admin.transcode.failed') : running ? t('video.admin.transcode.running') : t('video.admin.transcode.finished')}
        </span>
      </div>
      <p className="text-muted-foreground">{container && `${container} → `}HLS (fMP4)</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
        <dt className="text-muted-foreground">{t('video.admin.transcode.video')}</dt>
        <dd>{videoInput} {encodeVideo ? `→ H.264${target_height ? ` ${target_height}p` : ''}` : `· ${copy}`}</dd>
        <dt className="text-muted-foreground">{t('video.admin.transcode.audio')}</dt>
        <dd>
          {source?.no_audio
            ? t('video.admin.transcode.noAudio')
            : <>{audioInput} {!encodeAudio ? `· ${copy}` : audioOut === 'ac3' ? '→ AC-3 5.1 · 640 kb/s' : '→ AAC stereo · 192 kb/s'}</>}
        </dd>
      </dl>
      {error && <p className="max-w-sm wrap-anywhere whitespace-pre-wrap text-destructive">{error}</p>}
    </div>
  )
}

export function AdminTranscodePage() {
  const { t } = useTranslation()
  const sessions = useAdminTranscodes()
  const action = useAdminAction()
  if (sessions.isError) return <ErrorState error={sessions.error} onRetry={() => void sessions.refetch()} />
  if (!sessions.data) return <p className="py-8 text-center text-muted-foreground">{t('common.loading')}</p>
  if (sessions.data.length === 0) return <EmptyState title={t('video.admin.transcode.empty')} />

  return (
    <div className="glass inset-shadow-glass overflow-x-auto rounded-3xl p-2 ring-1 ring-glass-edge">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('video.admin.transcode.titleColumn')}</TableHead>
            <TableHead>{t('video.admin.transcode.user')}</TableHead>
            <TableHead>{t('video.admin.transcode.mode')}</TableHead>
            <TableHead>{t('video.admin.transcode.started')}</TableHead>
            <TableHead>{t('video.admin.transcode.lastAccess')}</TableHead>
            <TableHead />
          </TableRow>
        </TableHeader>
        <TableBody>
          {sessions.data.map((s) => (
            <TableRow key={s.id}>
              <TableCell>
                <TitleCell title={s.title} />
              </TableCell>
              <TableCell>
                {s.user ? (
                  <>
                    <Link to={`/admin/watching/${s.user.id}`} className={linkClass}>
                      {s.user.display_name}
                    </Link>
                    <p className="break-all text-xs text-muted-foreground">{s.user.email}</p>
                  </>
                ) : (
                  <span className="text-muted-foreground">—</span>
                )}
              </TableCell>
              <TableCell className="min-w-64 whitespace-normal">
                <ConversionCell session={s} />
              </TableCell>
              <TableCell>{formatDateTime(s.started_at)}</TableCell>
              <TableCell>{formatDateTime(s.last_access)}</TableCell>
              <TableCell className="text-right">
                <Button
                  variant="destructive"
                  size="sm"
                  onClick={() =>
                    action.mutate(
                      { path: `/admin/transcode/${s.id}`, method: 'DELETE' },
                      { onSuccess: () => toast.success(t('video.admin.transcode.stopped')), onError: (e) => toast.error(e.message) },
                    )
                  }
                >
                  {t('video.admin.transcode.stop')}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
