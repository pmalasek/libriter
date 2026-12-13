import { ArchiveRestoreIcon, BrushCleaningIcon, ListChecksIcon, PauseIcon, PlayIcon, RotateCcwIcon, Trash2Icon, XIcon, ZapIcon } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  formatBytes,
  formatDateTime,
  formatDuration,
  type OptimizeJob,
  type OptimizeJobAction,
  type OptimizeJobs,
  type OptimizeJobState,
  type OptimizeOriginal,
} from 'sceniter-shared'
import { EmptyState } from 'core-web/src/components/EmptyState'
import { ErrorState } from 'core-web/src/components/ErrorState'
import { LoadingList } from 'core-web/src/components/LoadingList'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from 'core-web/src/components/ui/alert-dialog'
import { Button } from 'core-web/src/components/ui/button'
import { Input } from 'core-web/src/components/ui/input'
import { Label } from 'core-web/src/components/ui/label'
import { Switch } from 'core-web/src/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'core-web/src/components/ui/table'
import { cn } from 'core-web/src/lib/utils'
import {
  useClearOptimizationJobs,
  useOptimizationJobAction,
  useOptimizationJobs,
  useOptimizationOriginals,
  useSaveOptimizationSettings,
} from '@/api/hooks'

const stateTone: Record<OptimizeJobState, string> = {
  queued: 'bg-muted text-muted-foreground',
  running: 'bg-primary/15 text-primary',
  verifying: 'bg-primary/15 text-primary',
  ready: 'bg-sky-500/15 text-sky-700 dark:text-sky-300',
  swapping: 'bg-sky-500/15 text-sky-700 dark:text-sky-300',
  done: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300',
  restoring: 'bg-sky-500/15 text-sky-700 dark:text-sky-300',
  restored: 'bg-muted text-muted-foreground',
  paused: 'bg-amber-500/15 text-amber-700 dark:text-amber-300',
  error: 'bg-destructive/15 text-destructive',
  cancelled: 'bg-muted text-muted-foreground',
}

/** Štítek stavu úlohy (i v seznamu doporučení). */
export function JobStateBadge({ state, progress }: { state: OptimizeJobState; progress?: number }) {
  const { t } = useTranslation()
  return (
    <span className={cn('inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium', stateTone[state])}>
      {t(`video.admin.optimization.jobStates.${state}`)}
      {state === 'running' && progress ? ` ${Math.round(progress * 100)} %` : ''}
    </span>
  )
}

/**
 * Akce, které jde v daném stavu úlohy provést. „Spustit hned“ má smysl,
 * když úloha čeká: ve frontě, pozastavená oknem či vypnutím, nebo hotová
 * k výměně při vypnuté frontě.
 */
function actionsFor(job: OptimizeJob, status: OptimizeJobs['status']): OptimizeJobAction[] {
  const waiting = !job.forced && (status.hold === 'window' || status.hold === 'disabled' || !status.enabled)
  switch (job.state) {
    case 'queued':
      return job.forced ? ['pause', 'cancel'] : ['force', 'pause', 'cancel']
    case 'running':
      return waiting && status.current === job.id && status.suspended ? ['force', 'pause', 'cancel'] : ['pause', 'cancel']
    case 'ready':
      return !job.forced && !status.enabled ? ['force', 'pause', 'cancel'] : ['pause', 'cancel']
    case 'paused':
      return ['resume', 'cancel']
    case 'error':
      return ['retry', 'cancel']
    case 'cancelled':
      return ['retry']
    case 'done':
      return job.backup_path ? ['restore'] : []
    default:
      return []
  }
}

const actionIcon: Record<OptimizeJobAction, typeof PlayIcon> = {
  pause: PauseIcon,
  resume: PlayIcon,
  cancel: XIcon,
  retry: RotateCcwIcon,
  restore: ArchiveRestoreIcon,
  delete_original: Trash2Icon,
  force: ZapIcon,
}

function useJobAction() {
  const { t } = useTranslation()
  const mutation = useOptimizationJobAction()
  return {
    pending: mutation.isPending,
    run: (id: string, action: OptimizeJobAction) =>
      mutation.mutate(
        { id, action },
        {
          onSuccess: () => toast.success(t(`video.admin.optimization.jobActions.${action}Done`)),
          onError: (err) => toast.error(err.message),
        },
      ),
  }
}

/** Fronta převodů: stav fronty a úlohy s postupem a akcemi. */
export function OptimizationQueue() {
  const { t } = useTranslation()
  const jobs = useOptimizationJobs()
  const action = useJobAction()
  const [confirm, setConfirm] = useState<{ job: OptimizeJob; action: OptimizeJobAction } | null>(null)
  const clear = useClearOptimizationJobs()

  if (jobs.isPending) return <LoadingList count={4} />
  if (jobs.error) return <ErrorState error={jobs.error} onRetry={() => void jobs.refetch()} />
  const { status, counts } = jobs.data
  const waiting = new Set(status.waiting_play)
  // Dokončené úlohy, které vyčištění smaže (hotové s originálem zůstanou).
  const finished = jobs.data.jobs.filter(
    (j) => j.state === 'restored' || j.state === 'error' || j.state === 'cancelled' || (j.state === 'done' && !j.backup_path),
  ).length

  return (
    <div className="space-y-4">
      <div
        className={cn(
          'rounded-xl border p-3 text-sm',
          status.enabled ? 'border-border' : 'border-amber-500/40 bg-amber-500/5',
        )}
      >
        <p className="font-medium">
          {status.enabled ? t('video.admin.optimization.queue.enabled') : t('video.admin.optimization.queue.disabled')}
        </p>
        <QueueSettingsForm key={`${status.enabled}:${status.window_start}:${status.window_end}`} status={status} />
        <p className="text-muted-foreground">
          {status.window
            ? t('video.admin.optimization.queue.window', { window: status.window })
            : t('video.admin.optimization.queue.anytime')}
          {status.enabled && status.hold && status.hold !== 'disabled'
            ? ` ${t(`video.admin.optimization.queue.holds.${status.hold}`, { defaultValue: '' })}`
            : ''}
        </p>
        <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1">
          <p className="flex flex-1 flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
            {(Object.keys(counts) as OptimizeJobState[]).map((s) => (
              <span key={s}>
                {t(`video.admin.optimization.jobStates.${s}`)}: <span className="tabular-nums">{counts[s]}</span>
              </span>
            ))}
          </p>
          {finished > 0 ? (
            <Button
              variant="outline"
              size="sm"
              disabled={clear.isPending}
              title={t('video.admin.optimization.queue.clearFinishedHint')}
              onClick={() =>
                clear.mutate(undefined, {
                  onSuccess: (r) => toast.success(t('video.admin.optimization.queue.clearedDone', { count: r.removed })),
                  onError: (err) => toast.error(err.message),
                })
              }
            >
              <BrushCleaningIcon />
              {t('video.admin.optimization.queue.clearFinished', { n: finished })}
            </Button>
          ) : null}
        </div>
      </div>

      {jobs.data.jobs.length === 0 ? (
        <EmptyState title={t('video.admin.optimization.queue.empty')} icon={ListChecksIcon} />
      ) : (
        <div className="rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="min-w-64">{t('video.admin.optimization.columns.title')}</TableHead>
                <TableHead className="min-w-40">{t('video.admin.optimization.queue.state')}</TableHead>
                <TableHead className="w-40 text-right">{t('video.admin.optimization.queue.size')}</TableHead>
                <TableHead className="w-44 text-right">{t('video.admin.optimization.queue.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {jobs.data.jobs.map((job) => (
                <TableRow key={job.id} className="align-top">
                  <TableCell>
                    <div className="font-medium">{job.title}</div>
                    <p className="break-all text-xs text-muted-foreground">{job.target_path ?? job.source_path}</p>
                    {job.error ? <p className="mt-1 max-w-xl wrap-anywhere text-xs text-destructive">{job.error}</p> : null}
                  </TableCell>
                  <TableCell className="text-sm">
                    <JobStateBadge state={job.state} />
                    {job.forced ? (
                      <span className="ml-1 inline-flex items-center gap-1 rounded-md bg-violet-500/15 px-2 py-0.5 text-xs font-medium text-violet-700 dark:text-violet-300">
                        <ZapIcon className="size-3" />
                        {t('video.admin.optimization.queue.forced')}
                      </span>
                    ) : null}
                    {job.state === 'running' ? <JobProgress job={job} suspended={status.current === job.id && status.suspended} /> : null}
                    {job.state === 'ready' && waiting.has(job.id) ? (
                      <p className="mt-1 text-xs text-muted-foreground">{t('video.admin.optimization.queue.waitingPlay')}</p>
                    ) : null}
                    {job.finished_at ? (
                      <p className="mt-1 text-xs text-muted-foreground">{formatDateTime(job.finished_at)}</p>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-right text-sm tabular-nums">
                    {formatBytes(job.source_size)}
                    {job.result_size ? (
                      <div className="text-xs text-muted-foreground">→ {formatBytes(job.result_size)}</div>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-right">
                    <div className="flex flex-wrap justify-end gap-1">
                      {actionsFor(job, status).map((a) => {
                        const Icon = actionIcon[a]
                        return (
                          <Button
                            key={a}
                            variant="outline"
                            size="sm"
                            disabled={action.pending}
                            onClick={() => (a === 'restore' || a === 'cancel' ? setConfirm({ job, action: a }) : action.run(job.id, a))}
                          >
                            <Icon />
                            {t(`video.admin.optimization.jobActions.${a}`)}
                          </Button>
                        )
                      })}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}

      <ConfirmJobAction
        confirm={confirm}
        onClose={() => setConfirm(null)}
        onConfirm={(c) => action.run(c.job.id, c.action)}
      />
    </div>
  )
}

/** Zapnutí fronty a denní časové okno; platí hned, bez restartu. */
function QueueSettingsForm({ status }: { status: OptimizeJobs['status'] }) {
  const { t } = useTranslation()
  const save = useSaveOptimizationSettings()
  const [enabled, setEnabled] = useState(status.enabled)
  const [start, setStart] = useState(status.window_start)
  const [end, setEnd] = useState(status.window_end)
  const dirty = enabled !== status.enabled || start !== status.window_start || end !== status.window_end
  return (
    <form
      className="my-3 flex flex-wrap items-end gap-x-4 gap-y-2"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate(
          { enabled, window_start: start, window_end: end },
          {
            onSuccess: () => toast.success(t('video.admin.optimization.queue.settingsSaved')),
            onError: (err) => toast.error(err.message),
          },
        )
      }}
    >
      <div className="flex items-center gap-2 self-center">
        <Switch id="opt-queue-enabled" checked={enabled} onCheckedChange={setEnabled} />
        <Label htmlFor="opt-queue-enabled">{t('video.admin.optimization.queue.enabledLabel')}</Label>
      </div>
      <div className="grid gap-1">
        <Label htmlFor="opt-window-start" className="text-xs text-muted-foreground">
          {t('video.admin.optimization.queue.windowFrom')}
        </Label>
        <Input id="opt-window-start" type="time" className="w-32" value={start} required onChange={(e) => setStart(e.target.value)} />
      </div>
      <div className="grid gap-1">
        <Label htmlFor="opt-window-end" className="text-xs text-muted-foreground">
          {t('video.admin.optimization.queue.windowTo')}
        </Label>
        <Input id="opt-window-end" type="time" className="w-32" value={end} required onChange={(e) => setEnd(e.target.value)} />
      </div>
      <Button type="submit" size="sm" disabled={!dirty || save.isPending}>
        {save.isPending ? t('common.saving') : t('common.save')}
      </Button>
      <p className="basis-full text-xs text-muted-foreground">{t('video.admin.optimization.queue.windowHint')}</p>
    </form>
  )
}

function JobProgress({ job, suspended }: { job: OptimizeJob; suspended: boolean }) {
  const { t } = useTranslation()
  const pct = Math.round(job.progress * 100)
  return (
    <div className="mt-2 space-y-1">
      <div className="h-1.5 w-36 overflow-hidden rounded-full bg-muted">
        <div className="h-full rounded-full bg-primary transition-all" style={{ width: `${pct}%` }} />
      </div>
      <p className="text-xs text-muted-foreground tabular-nums">
        {pct} %
        {job.speed ? ` · ${job.speed.toFixed(1)}×` : ''}
        {job.eta_seconds && !suspended ? ` · ${t('video.admin.optimization.queue.eta', { time: formatDuration(job.eta_seconds) })}` : ''}
        {suspended ? ` · ${t('video.admin.optimization.queue.suspended')}` : ''}
      </p>
    </div>
  )
}

function ConfirmJobAction({
  confirm,
  onClose,
  onConfirm,
}: {
  confirm: { job: { id: string; title: string }; action: OptimizeJobAction } | null
  onClose: () => void
  onConfirm: (c: { job: { id: string; title: string }; action: OptimizeJobAction }) => void
}) {
  const { t } = useTranslation()
  const a = confirm?.action
  return (
    <AlertDialog open={confirm !== null} onOpenChange={(open) => !open && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{a ? t(`video.admin.optimization.confirm.${a}Title`, { defaultValue: '' }) : ''}</AlertDialogTitle>
          <AlertDialogDescription>
            {a ? t(`video.admin.optimization.confirm.${a}Text`, { title: confirm?.job.title, defaultValue: '' }) : ''}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
          <AlertDialogAction
            className={a === 'delete_original' ? 'bg-destructive text-white hover:bg-destructive/90' : undefined}
            onClick={() => {
              if (confirm) onConfirm(confirm)
              onClose()
            }}
          >
            {a ? t(`video.admin.optimization.jobActions.${a}`) : ''}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

/** Originály nahrazené převodem: obnova nebo ruční smazání, volné místo. */
export function OptimizationOriginals() {
  const { t } = useTranslation()
  const originals = useOptimizationOriginals()
  const action = useJobAction()
  const [confirm, setConfirm] = useState<{ job: { id: string; title: string }; action: OptimizeJobAction } | null>(null)

  if (originals.isPending) return <LoadingList count={4} />
  if (originals.error) return <ErrorState error={originals.error} onRetry={() => void originals.refetch()} />
  const data = originals.data
  const ask = (o: OptimizeOriginal, a: OptimizeJobAction) => setConfirm({ job: { id: o.job_id, title: o.title }, action: a })

  return (
    <div className="space-y-4">
      <p className="max-w-3xl text-sm text-muted-foreground">{t('video.admin.optimization.originals.intro')}</p>
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border p-3">
          <div className="text-2xl font-semibold tabular-nums">{formatBytes(data.total_size)}</div>
          <div className="text-sm text-muted-foreground">
            {t('video.admin.optimization.originals.total', { count: data.items.length })}
          </div>
        </div>
        {data.disks.map((d) => (
          <div key={d.library_id} className="rounded-xl border p-3">
            <div className="text-2xl font-semibold tabular-nums">{formatBytes(d.free)}</div>
            <div className="text-sm text-muted-foreground">
              {t('video.admin.optimization.originals.free', { name: d.name, total: formatBytes(d.total) })}
            </div>
          </div>
        ))}
      </div>

      {data.items.length === 0 ? (
        <EmptyState title={t('video.admin.optimization.originals.empty')} icon={ArchiveRestoreIcon} />
      ) : (
        <div className="rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="min-w-64">{t('video.admin.optimization.columns.title')}</TableHead>
                <TableHead className="w-40 text-right">{t('video.admin.optimization.queue.size')}</TableHead>
                <TableHead className="w-36">{t('video.admin.optimization.originals.replaced')}</TableHead>
                <TableHead className="w-56 text-right">{t('video.admin.optimization.queue.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.items.map((o) => (
                <TableRow key={o.job_id} className="align-top">
                  <TableCell>
                    <div className="font-medium">{o.title}</div>
                    <p className="break-all text-xs text-muted-foreground">{o.path}</p>
                    <p className="break-all text-xs text-muted-foreground">→ {o.target_path}</p>
                  </TableCell>
                  <TableCell className="text-right text-sm tabular-nums">
                    {formatBytes(o.size)}
                    <div className="text-xs text-muted-foreground">
                      {t('video.admin.optimization.originals.result', { size: formatBytes(o.result_size) })}
                    </div>
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {o.finished_at ? formatDateTime(o.finished_at) : '–'}
                  </TableCell>
                  <TableCell className="text-right">
                    <div className="flex flex-wrap justify-end gap-1">
                      <Button variant="outline" size="sm" disabled={action.pending} onClick={() => ask(o, 'restore')}>
                        <ArchiveRestoreIcon />
                        {t('video.admin.optimization.jobActions.restore')}
                      </Button>
                      <Button variant="outline" size="sm" disabled={action.pending} onClick={() => ask(o, 'delete_original')}>
                        <Trash2Icon />
                        {t('video.admin.optimization.jobActions.delete_original')}
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      <ConfirmJobAction confirm={confirm} onClose={() => setConfirm(null)} onConfirm={(c) => action.run(c.job.id, c.action)} />
    </div>
  )
}
