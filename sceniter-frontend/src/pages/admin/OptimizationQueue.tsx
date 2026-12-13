import { ArchiveRestoreIcon, BrushCleaningIcon, ListChecksIcon, PauseIcon, PlayIcon, RotateCcwIcon, Trash2Icon, XIcon, ZapIcon } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  formatBytes,
  formatDateTime,
  formatDuration,
  type OptimizeDayWindow,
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'core-web/src/components/ui/select'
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
import { BulkBar, BulkProgress, SelectAllHint, type Selection } from './OptimizationBulk'
import { Pager, ScoreBadge } from './OptimizationParts'

const ALL = 'all'
const noSelection = (): Selection => ({ all: false, ids: new Set() })

/** Přepne úlohy v (vyjmenovaném) výběru; „vše podle filtru“ se tím zruší na výčet. */
function toggleIds(sel: Selection, ids: string[], on: boolean): Selection {
  const next = new Set(sel.all ? [] : sel.ids)
  for (const id of ids) {
    if (on) next.add(id)
    else next.delete(id)
  }
  return { all: false, ids: next }
}

function selectedCount(sel: Selection, total: number): number {
  return sel.all ? total : sel.ids.size
}

function isSelected(sel: Selection, id: string): boolean {
  return sel.all || sel.ids.has(id)
}
const FILTER_STATES: OptimizeJobState[] = ['queued', 'running', 'ready', 'paused', 'done', 'error', 'cancelled', 'restored']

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
function JobStateBadge({ state, progress }: { state: OptimizeJobState; progress?: number }) {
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
  const [stateFilter, setStateFilter] = useState<OptimizeJobState | undefined>()
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const [selection, setSelection] = useState<Selection>(noSelection)
  const jobs = useOptimizationJobs({ state: stateFilter ? [stateFilter] : undefined, q, page })
  const action = useJobAction()
  const [confirm, setConfirm] = useState<{ job: OptimizeJob; action: OptimizeJobAction } | null>(null)
  const clear = useClearOptimizationJobs()

  if (jobs.isPending) return <LoadingList count={4} />
  if (jobs.error) return <ErrorState error={jobs.error} onRetry={() => void jobs.refetch()} />
  const { status, counts, summary } = jobs.data
  const waiting = new Set(status.waiting_play)
  // Dokončené úlohy, které vyčištění smaže (hotové s originálem zůstanou).
  const finished = jobs.data.clearable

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
        <QueueSettingsForm key={`${status.enabled}:${JSON.stringify(status.days)}`} status={status} />
        <p className="text-muted-foreground">
          <TodayWindow days={status.days} />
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
        {summary.pending > 0 ? (
          <p className="mt-1 text-sm">
            {t('video.admin.optimization.queue.remaining', {
              count: summary.pending,
              time: formatDuration(summary.remaining_seconds),
              size: formatBytes(summary.source_size),
            })}
            {summary.finish_at
              ? ` ${t('video.admin.optimization.queue.finishAt', { date: formatDateTime(summary.finish_at) })}`
              : summary.no_days
                ? ` ${t('video.admin.optimization.queue.noDays')}`
                : ''}
            <span className="text-xs text-muted-foreground">
              {' '}
              {summary.speeds.measured
                ? t('video.admin.optimization.queue.speedMeasured', { speed: summary.speeds.encode.toFixed(1) })
                : t('video.admin.optimization.queue.speedDefault')}
            </span>
          </p>
        ) : null}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Select
          value={stateFilter ?? ALL}
          onValueChange={(v) => {
            setStateFilter(v === ALL ? undefined : (v as OptimizeJobState))
            setPage(1)
            setSelection(noSelection())
          }}
        >
          <SelectTrigger className="w-auto min-w-40" aria-label={t('video.admin.optimization.queue.state')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL}>{t('video.admin.optimization.queue.allStates')}</SelectItem>
            {FILTER_STATES.map((s) => (
              <SelectItem key={s} value={s}>
                {t(`video.admin.optimization.jobStates.${s}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Input
          className="w-56"
          type="search"
          defaultValue={q}
          placeholder={t('video.admin.optimization.search')}
          aria-label={t('video.admin.optimization.search')}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              setQ(e.currentTarget.value.trim())
              setPage(1)
              setSelection(noSelection())
            }
          }}
          onBlur={(e) => {
            if (e.currentTarget.value.trim() !== q) {
              setQ(e.currentTarget.value.trim())
              setPage(1)
              setSelection(noSelection())
            }
          }}
        />
      </div>

      <BulkProgress bulk={status.bulk} />
      <BulkBar
        count={selectedCount(selection, jobs.data.total)}
        actions={[
          { action: 'force', icon: ZapIcon },
          { action: 'pause', icon: PauseIcon },
          { action: 'resume', icon: PlayIcon },
          { action: 'retry', icon: RotateCcwIcon },
          { action: 'cancel', icon: XIcon, destructive: true },
        ]}
        confirm={['cancel']}
        running={Boolean(status.bulk?.running)}
        request={(a) =>
          selection.all
            ? { action: a, filter: { state: stateFilter, q } }
            : { action: a, job_ids: [...selection.ids] }
        }
        onDone={() => setSelection(noSelection())}
      />
      <SelectAllHint
        selection={selection}
        pageIds={jobs.data.jobs.map((j) => j.id)}
        total={jobs.data.total}
        onSelectAll={() => setSelection({ all: true })}
      />

      {jobs.data.jobs.length === 0 ? (
        <EmptyState title={t('video.admin.optimization.queue.empty')} icon={ListChecksIcon} />
      ) : (
        <div className="rounded-xl border">
          <Table className="md:table-fixed [&_td]:whitespace-normal [&_th]:whitespace-normal">
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <input
                    type="checkbox"
                    className="size-4 accent-primary"
                    aria-label={t('video.admin.optimization.enqueue.selectPage')}
                    checked={jobs.data.jobs.length > 0 && jobs.data.jobs.every((j) => isSelected(selection, j.id))}
                    onChange={(e) =>
                      setSelection(toggleIds(selection, jobs.data.jobs.map((j) => j.id), e.currentTarget.checked))
                    }
                  />
                </TableHead>
                <TableHead>{t('video.admin.optimization.columns.title')}</TableHead>
                <TableHead className="w-[26%]">{t('video.admin.optimization.queue.state')}</TableHead>
                <TableHead className="w-28 text-right">{t('video.admin.optimization.queue.size')}</TableHead>
                <TableHead className="w-[22%] text-right">{t('video.admin.optimization.queue.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {jobs.data.jobs.map((job) => (
                <TableRow key={job.id} className="align-top" data-state={isSelected(selection, job.id) ? 'selected' : undefined}>
                  <TableCell>
                    <input
                      type="checkbox"
                      className="mt-1 size-4 accent-primary"
                      aria-label={t('video.admin.optimization.enqueue.select', { title: job.title })}
                      checked={isSelected(selection, job.id)}
                      onChange={(e) => setSelection(toggleIds(selection, [job.id], e.currentTarget.checked))}
                    />
                  </TableCell>
                  <TableCell>
                    <div className="font-medium">{job.title}</div>
                    <p className="break-all text-xs text-muted-foreground">{job.target_path ?? job.source_path}</p>
                    {job.error ? <p className="mt-1 max-w-xl wrap-anywhere text-xs text-destructive">{job.error}</p> : null}
                  </TableCell>
                  <TableCell className="text-sm">
                    <JobStateBadge state={job.state} />
                    {job.forced && !['done', 'restored', 'error', 'cancelled'].includes(job.state) ? (
                      <span className="ml-1 inline-flex items-center gap-1 rounded-md bg-violet-500/15 px-2 py-0.5 text-xs font-medium text-violet-700 dark:text-violet-300">
                        <ZapIcon className="size-3" />
                        {t('video.admin.optimization.queue.forced')}
                      </span>
                    ) : null}
                    {job.state === 'queued' ? (
                      <div className="mt-1 flex flex-wrap items-center gap-2">
                        <ScoreBadge score={job.score} />
                        {job.est_seconds > 0 ? (
                          <span className="text-xs text-muted-foreground">
                            {t('video.admin.optimization.queue.estimate', { time: formatDuration(job.est_seconds) })}
                          </span>
                        ) : null}
                      </div>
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
      <Pager page={jobs.data.page} perPage={jobs.data.per_page} total={jobs.data.total} onPage={setPage} />

      <ConfirmJobAction
        confirm={confirm}
        onClose={() => setConfirm(null)}
        onConfirm={(c) => action.run(c.job.id, c.action)}
      />
    </div>
  )
}

/** Index dne v týdnu s pondělím jako 0. */
function weekdayIndex(d: Date): number {
  return (d.getDay() + 6) % 7
}

/** Název dne v týdnu (0 = pondělí) v jazyce rozhraní. */
function dayName(i: number, lang: string, style: 'long' | 'short' = 'long'): string {
  // 14. 12. 2026 je pondělí.
  return new Intl.DateTimeFormat(lang, { weekday: style }).format(new Date(2026, 11, 14 + i))
}

/** Dnešní okno převodů jednou větou. */
function TodayWindow({ days }: { days: OptimizeDayWindow[] }) {
  const { t } = useTranslation()
  const [today] = useState(() => weekdayIndex(new Date()))
  if (days.length === 7 && days.every((d) => d.on && d.start === d.end)) return <>{t('video.admin.optimization.queue.anytime')}</>
  const d = days[today]
  if (!d?.on) return <>{t('video.admin.optimization.queue.todayOff')}</>
  const window = d.start === d.end ? t('video.admin.optimization.queue.allDay').toLowerCase() : `${d.start}–${d.end}`
  return <>{t('video.admin.optimization.queue.today', { window })}</>
}

const DEFAULT_DAY: OptimizeDayWindow = { on: true, start: '00:00', end: '06:00' }

/** Zapnutí fronty a okna převodů po dnech v týdnu; platí hned, bez restartu. */
function QueueSettingsForm({ status }: { status: OptimizeJobs['status'] }) {
  const { t, i18n } = useTranslation()
  const save = useSaveOptimizationSettings()
  const [enabled, setEnabled] = useState(status.enabled)
  const [days, setDays] = useState<OptimizeDayWindow[]>(() =>
    status.days.length === 7 ? status.days : Array.from({ length: 7 }, () => DEFAULT_DAY),
  )
  const dirty = enabled !== status.enabled || JSON.stringify(days) !== JSON.stringify(status.days)
  const setDay = (i: number, patch: Partial<OptimizeDayWindow>) =>
    setDays((prev) => prev.map((d, j) => (j === i ? { ...d, ...patch } : d)))
  return (
    <form
      className="my-3 space-y-3"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate(
          { enabled, days },
          {
            onSuccess: () => toast.success(t('video.admin.optimization.queue.settingsSaved')),
            onError: (err) => toast.error(err.message),
          },
        )
      }}
    >
      <div className="flex items-center gap-2">
        <Switch id="opt-queue-enabled" checked={enabled} onCheckedChange={setEnabled} />
        <Label htmlFor="opt-queue-enabled">{t('video.admin.optimization.queue.enabledLabel')}</Label>
      </div>
      <fieldset className="space-y-1.5">
        <legend className="mb-1 text-xs font-medium text-muted-foreground">{t('video.admin.optimization.queue.schedule')}</legend>
        {days.map((d, i) => {
          const allDay = d.start === d.end
          const name = dayName(i, i18n.language)
          return (
            <div key={i} className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <label className="flex w-32 items-center gap-2">
                <input
                  type="checkbox"
                  className="size-4 accent-primary"
                  checked={d.on}
                  onChange={(e) => setDay(i, { on: e.currentTarget.checked })}
                />
                <span className={cn('capitalize', !d.on && 'text-muted-foreground')}>{name}</span>
              </label>
              <Input
                type="time"
                className="h-8 w-28"
                aria-label={`${name}: ${t('video.admin.optimization.queue.windowFrom')}`}
                value={d.start}
                required
                disabled={!d.on || allDay}
                onChange={(e) => setDay(i, { start: e.target.value })}
              />
              <span className="text-muted-foreground">–</span>
              <Input
                type="time"
                className="h-8 w-28"
                aria-label={`${name}: ${t('video.admin.optimization.queue.windowTo')}`}
                value={d.end}
                required
                disabled={!d.on || allDay}
                onChange={(e) => setDay(i, { end: e.target.value })}
              />
              <label className={cn('flex items-center gap-2 text-sm', !d.on && 'text-muted-foreground')}>
                <input
                  type="checkbox"
                  className="size-4 accent-primary"
                  checked={allDay}
                  disabled={!d.on}
                  onChange={(e) =>
                    setDay(i, e.currentTarget.checked ? { start: '00:00', end: '00:00' } : { start: DEFAULT_DAY.start, end: DEFAULT_DAY.end })
                  }
                />
                {t('video.admin.optimization.queue.allDay')}
              </label>
              {i === 0 ? (
                <Button type="button" variant="ghost" size="sm" onClick={() => setDays((prev) => prev.map(() => ({ ...prev[0] })))}>
                  {t('video.admin.optimization.queue.copyDay', { day: dayName(0, i18n.language) })}
                </Button>
              ) : null}
            </div>
          )
        })}
      </fieldset>
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" size="sm" disabled={!dirty || save.isPending}>
          {save.isPending ? t('common.saving') : t('common.save')}
        </Button>
        <p className="text-xs text-muted-foreground">{t('video.admin.optimization.queue.windowHint')}</p>
      </div>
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
            variant={a === 'delete_original' ? 'destructive' : 'default'}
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
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const originals = useOptimizationOriginals(q, page)
  const action = useJobAction()
  const [selection, setSelection] = useState<Selection>(noSelection)
  const [confirm, setConfirm] = useState<{ job: { id: string; title: string }; action: OptimizeJobAction } | null>(null)

  if (originals.isPending) return <LoadingList count={4} />
  if (originals.error) return <ErrorState error={originals.error} onRetry={() => void originals.refetch()} />
  const data = originals.data
  const ask = (o: OptimizeOriginal, a: OptimizeJobAction) => setConfirm({ job: { id: o.job_id, title: o.title }, action: a })
  const pageIds = data.items.map((o) => o.job_id)
  // Velikost výběru: u „vše podle filtru“ součet ze serveru, jinak ze stránky
  // (vybrané na jiných stránkách tu nejsou – velikost je pak dolní odhad).
  const selectedSize = selection.all
    ? data.total_size
    : data.items.filter((o) => selection.ids.has(o.job_id)).reduce((sum, o) => sum + o.size, 0)

  return (
    <div className="space-y-4">
      <p className="max-w-3xl text-sm text-muted-foreground">{t('video.admin.optimization.originals.intro')}</p>
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border p-3">
          <div className="text-2xl font-semibold tabular-nums">{formatBytes(data.total_size)}</div>
          <div className="text-sm text-muted-foreground">
            {t('video.admin.optimization.originals.total', { count: data.total })}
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

      <Input
        className="w-56"
        type="search"
        defaultValue={q}
        placeholder={t('video.admin.optimization.search')}
        aria-label={t('video.admin.optimization.search')}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            setQ(e.currentTarget.value.trim())
            setPage(1)
            setSelection(noSelection())
          }
        }}
        onBlur={(e) => {
          if (e.currentTarget.value.trim() !== q) {
            setQ(e.currentTarget.value.trim())
            setPage(1)
            setSelection(noSelection())
          }
        }}
      />

      <BulkProgress bulk={data.bulk} />
      <BulkBar
        count={selectedCount(selection, data.total)}
        size={formatBytes(selectedSize)}
        actions={[
          { action: 'restore', icon: ArchiveRestoreIcon },
          { action: 'delete_original', icon: Trash2Icon, destructive: true },
        ]}
        confirm={['restore', 'delete_original']}
        running={Boolean(data.bulk?.running)}
        request={(a) =>
          selection.all
            ? { action: a, filter: { originals: true, q } }
            : { action: a, job_ids: [...selection.ids] }
        }
        onDone={() => setSelection(noSelection())}
      />
      <SelectAllHint selection={selection} pageIds={pageIds} total={data.total} onSelectAll={() => setSelection({ all: true })} />

      {data.items.length === 0 ? (
        <EmptyState title={t('video.admin.optimization.originals.empty')} icon={ArchiveRestoreIcon} />
      ) : (
        <div className="rounded-xl border">
          <Table className="md:table-fixed [&_td]:whitespace-normal [&_th]:whitespace-normal">
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <input
                    type="checkbox"
                    className="size-4 accent-primary"
                    aria-label={t('video.admin.optimization.enqueue.selectPage')}
                    checked={pageIds.length > 0 && pageIds.every((id) => isSelected(selection, id))}
                    onChange={(e) => setSelection(toggleIds(selection, pageIds, e.currentTarget.checked))}
                  />
                </TableHead>
                <TableHead>{t('video.admin.optimization.columns.title')}</TableHead>
                <TableHead className="w-32 text-right">{t('video.admin.optimization.queue.size')}</TableHead>
                <TableHead className="w-32">{t('video.admin.optimization.originals.replaced')}</TableHead>
                <TableHead className="w-[24%] text-right">{t('video.admin.optimization.queue.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.items.map((o) => (
                <TableRow key={o.job_id} className="align-top" data-state={isSelected(selection, o.job_id) ? 'selected' : undefined}>
                  <TableCell>
                    <input
                      type="checkbox"
                      className="mt-1 size-4 accent-primary"
                      aria-label={t('video.admin.optimization.enqueue.select', { title: o.title })}
                      checked={isSelected(selection, o.job_id)}
                      onChange={(e) => setSelection(toggleIds(selection, [o.job_id], e.currentTarget.checked))}
                    />
                  </TableCell>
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
      <Pager page={data.page} perPage={data.per_page} total={data.total} onPage={setPage} />
      <ConfirmJobAction confirm={confirm} onClose={() => setConfirm(null)} onConfirm={(c) => action.run(c.job.id, c.action)} />
    </div>
  )
}
