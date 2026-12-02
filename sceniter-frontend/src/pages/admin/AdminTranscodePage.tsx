import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { toast } from 'sonner'
import { episodeCode, formatDateTime, type TranscodeSession } from 'sceniter-shared'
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
              <TableCell>
                {t(`video.player.mode.${s.mode}`)}
                {s.error ? <p className="text-xs text-destructive">{s.error}</p> : null}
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
