import { ListPlusIcon, RefreshCwIcon, Settings2Icon, SparklesIcon, XIcon } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'
import { toast } from 'sonner'
import {
  episodeCode,
  formatBytes,
  formatDuration,
  languageName,
  type OptimizeAction,
  type OptimizeEnqueueResult,
  type OptimizeFilters,
  type OptimizeGoal,
  type OptimizeItem,
  type OptimizePlan,
  type OptimizeShow,
  type OptimizeTrack,
  queryKeys,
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
import { Badge } from 'core-web/src/components/ui/badge'
import { Button } from 'core-web/src/components/ui/button'
import { Input } from 'core-web/src/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'core-web/src/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'core-web/src/components/ui/table'
import { cn } from 'core-web/src/lib/utils'
import {
  useAdminLibraries,
  useEnqueueOptimization,
  useOptimization,
  useOptimizationShows,
  useReprobe,
  useScannerStatus,
} from '@/api/hooks'
import { Pager, ScoreBadge } from './OptimizationParts'
import { OptimizationOriginals, OptimizationQueue } from './OptimizationQueue'
import { OptimizationProfilesDialog } from './OptimizationProfilesDialog'

const ANY = 'any'
const GOALS: OptimizeGoal[] = ['both', 'compatibility', 'space']
const ACTIONS = ['todo', 'convert', 'optional', 'review', 'none', 'all'] as const
const OPERATIONS = ['encode', 'remux', 'audio', 'subtitles'] as const
const PRIORITIES = ['transcode', 'audio', 'remux', 'space'] as const
const VIEWS = ['suggestions', 'queue', 'originals'] as const
type View = (typeof VIEWS)[number]

/** Filtry ze search params (sdílitelná adresa, zpět v prohlížeči). */
function readFilters(sp: URLSearchParams): OptimizeFilters {
  const get = (k: string) => sp.get(k) || undefined
  const surround = sp.get('surround')
  return {
    goal: get('goal') as OptimizeGoal | undefined,
    library: get('library'),
    show: get('show'),
    kind: get('kind') as OptimizeFilters['kind'],
    action: get('action') as OptimizeFilters['action'],
    operation: get('operation') as OptimizeFilters['operation'],
    client: get('client'),
    priority: get('priority') as OptimizeFilters['priority'],
    surround: surround === '1' ? true : surround === '0' ? false : undefined,
    q: get('q'),
  }
}

function trackLabel(tr: OptimizeTrack): string {
  const ch = tr.channels ? (tr.channels >= 6 ? ` ${tr.channels - 1}.1` : tr.channels === 1 ? ' mono' : ' 2.0') : ''
  return `${tr.codec.toUpperCase()}${ch}${tr.language ? ` ${tr.language}` : ''}`
}

/**
 * Lze soubor zařadit do fronty? (je co převést; zařazené v seznamu nejsou).
 * Ve filtru „K ruční kontrole“ jde vybrat soubory s plánem „Převést i tak“.
 */
function selectable(item: OptimizeItem, acceptLoss = false): boolean {
  if (acceptLoss) return item.plan.action === 'review' && !!item.force_plan
  return item.plan.action === 'convert' || item.plan.action === 'optional'
}

/**
 * Optimalizace knihovny: které soubory převést do cílového formátu (MP4,
 * H.264, AAC stereo + původní 5.1), proč a co to ušetří; fronta převodů
 * a originály nahrazených souborů.
 */
export function AdminOptimizationPage() {
  const { t } = useTranslation()
  const [sp, setSp] = useSearchParams()
  const [profilesOpen, setProfilesOpen] = useState(false)
  const view: View = (VIEWS as readonly string[]).includes(sp.get('view') ?? '') ? (sp.get('view') as View) : 'suggestions'

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <nav className="inline-flex rounded-lg bg-muted p-1" aria-label={t('video.admin.optimization.views.label')}>
          {VIEWS.map((v) => (
            <button
              key={v}
              type="button"
              onClick={() =>
                setSp(
                  (prev) => {
                    const next = new URLSearchParams(prev)
                    if (v === 'suggestions') next.delete('view')
                    else next.set('view', v)
                    return next
                  },
                  { replace: true },
                )
              }
              aria-pressed={view === v}
              className={cn(
                'rounded-md px-3 py-1.5 text-sm font-medium text-muted-foreground transition-colors',
                view === v && 'bg-background text-foreground shadow-sm',
              )}
            >
              {t(`video.admin.optimization.views.${v}`)}
            </button>
          ))}
        </nav>
        <Button variant="outline" size="sm" onClick={() => setProfilesOpen(true)}>
          <Settings2Icon />
          {t('video.admin.optimization.profiles.open')}
        </Button>
      </div>
      {view === 'queue' ? <OptimizationQueue /> : view === 'originals' ? <OptimizationOriginals /> : <Suggestions />}
      <OptimizationProfilesDialog open={profilesOpen} onOpenChange={setProfilesOpen} />
    </div>
  )
}

function Suggestions() {
  const { t } = useTranslation()
  const [sp, setSp] = useSearchParams()
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const filters = useMemo(() => readFilters(sp), [sp])
  const page = Math.max(1, Number(sp.get('page')) || 1)
  const data = useOptimization(filters, page)
  const byShow = sp.get('group') === 'show' && !filters.show
  const shows = useOptimizationShows(filters, page, byShow)
  const libraries = useAdminLibraries()

  const set = (key: string, value: string | undefined) =>
    setSp(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (!value || value === ANY) next.delete(key)
        else next.set(key, value)
        if (key !== 'page') next.delete('page')
        return next
      },
      { replace: true },
    )
  const setFilter = (key: string, value: string | undefined) => {
    const norm = value && value !== ANY ? value : undefined
    if ((sp.get(key) || undefined) !== norm) setSelected(new Set())
    set(key, value)
  }
  const toggle = (id: string, on: boolean) =>
    setSelected((prev) => {
      const next = new Set(prev)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })

  const goal = filters.goal ?? 'both'
  const acceptLoss = filters.action === 'review'
  const pageItems = data.data?.items.filter((i) => selectable(i, acceptLoss)) ?? []
  const allOnPage = pageItems.length > 0 && pageItems.every((i) => selected.has(i.media_id))

  return (
    <div className="space-y-4">
      <p className="max-w-3xl text-sm text-muted-foreground">{t('video.admin.optimization.intro')}</p>

      <nav className="inline-flex rounded-lg bg-muted p-1" aria-label={t('video.admin.optimization.goal')}>
        {GOALS.map((g) => (
          <button
            key={g}
            type="button"
            onClick={() => setFilter('goal', g === 'both' ? undefined : g)}
            aria-pressed={goal === g}
            className={cn(
              'rounded-md px-3 py-1.5 text-sm font-medium text-muted-foreground transition-colors',
              goal === g && 'bg-background text-foreground shadow-sm',
            )}
          >
            {t(`video.admin.optimization.goals.${g}`)}
          </button>
        ))}
      </nav>

      {data.data ? <Summary list={data.data} onAction={(a) => setFilter('action', a)} /> : null}

      <div className="flex flex-wrap items-center gap-2">
        <FilterSelect
          label={t('video.admin.playback.library')}
          value={filters.library}
          onChange={(v) => setFilter('library', v)}
          options={(libraries.data ?? []).map((l) => [l.id, l.name])}
          anyLabel={t('video.admin.playback.allLibraries')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.kind')}
          value={filters.kind}
          onChange={(v) => setFilter('kind', v)}
          options={[
            ['movie', t('video.admin.optimization.kinds.movie')],
            ['episode', t('video.admin.optimization.kinds.episode')],
          ]}
          anyLabel={t('video.admin.optimization.kinds.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.action')}
          value={filters.action === 'todo' ? undefined : filters.action}
          onChange={(v) => setFilter('action', v)}
          options={ACTIONS.filter((a) => a !== 'todo').map((a) => [a, t(`video.admin.optimization.actions.${a}`)])}
          anyLabel={t('video.admin.optimization.actions.todo')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.operation')}
          value={filters.operation}
          onChange={(v) => setFilter('operation', v)}
          options={OPERATIONS.map((o) => [o, t(`video.admin.optimization.operations.${o}`)])}
          anyLabel={t('video.admin.optimization.operations.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.priority')}
          value={filters.priority}
          onChange={(v) => setFilter('priority', v)}
          options={PRIORITIES.map((p) => [p, t(`video.admin.optimization.priorities.${p}`)])}
          anyLabel={t('video.admin.optimization.priorities.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.client')}
          value={filters.client}
          onChange={(v) => setFilter('client', v)}
          options={(data.data?.clients ?? []).map((c) => [c, t(`video.admin.optimization.clients.${c}`, { defaultValue: c })])}
          anyLabel={t('video.admin.optimization.clients.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.surround')}
          value={filters.surround === undefined ? undefined : filters.surround ? '1' : '0'}
          onChange={(v) => setFilter('surround', v)}
          options={[
            ['1', t('video.admin.optimization.surround.yes')],
            ['0', t('video.admin.optimization.surround.no')],
          ]}
          anyLabel={t('video.admin.optimization.surround.any')}
        />
        <Input
          className="w-56"
          type="search"
          defaultValue={filters.q ?? ''}
          placeholder={t('video.admin.optimization.search')}
          aria-label={t('video.admin.optimization.search')}
          onKeyDown={(e) => {
            if (e.key === 'Enter') setFilter('q', e.currentTarget.value.trim())
          }}
          onBlur={(e) => setFilter('q', e.currentTarget.value.trim())}
        />
        {filters.show ? (
          <Button variant="secondary" size="sm" onClick={() => setFilter('show', undefined)}>
            {t('video.admin.optimization.group.showFilter', { title: data.data?.items[0]?.title ?? '…' })}
            <XIcon aria-label={t('video.admin.optimization.group.clearShow')} />
          </Button>
        ) : (
          <nav className="inline-flex rounded-lg bg-muted p-1" aria-label={t('video.admin.optimization.group.label')}>
            {(['files', 'show'] as const).map((g) => (
              <button
                key={g}
                type="button"
                onClick={() => set('group', g === 'show' ? 'show' : undefined)}
                aria-pressed={(g === 'show') === byShow}
                className={cn(
                  'rounded-md px-3 py-1 text-sm font-medium text-muted-foreground transition-colors',
                  (g === 'show') === byShow && 'bg-background text-foreground shadow-sm',
                )}
              >
                {t(`video.admin.optimization.group.${g}`)}
              </button>
            ))}
          </nav>
        )}
      </div>

      <EnqueueBar
        filters={filters}
        selected={[...selected]}
        filtered={data.data ? enqueueable(data.data.counts.action, filters.action) : 0}
        acceptLoss={acceptLoss}
        onDone={() => setSelected(new Set())}
      />

      {data.data && data.data.incomplete > 0 ? <IncompleteNote count={data.data.incomplete} /> : null}

      {!byShow && data.data && data.data.queued > 0 ? (
        <p className="text-sm text-muted-foreground">
          {t('video.admin.optimization.queuedNote', { count: data.data.queued })}{' '}
          <button
            type="button"
            className="font-medium text-primary underline-offset-4 hover:underline"
            onClick={() =>
              setSp(new URLSearchParams({ view: 'queue' }), { replace: true })
            }
          >
            {t('video.admin.optimization.showQueue')}
          </button>
        </p>
      ) : null}

      {byShow ? (
        <ShowsView
          filters={filters}
          data={shows.data}
          pending={shows.isPending}
          error={shows.error}
          usageDays={data.data?.usage_days ?? 90}
          onRetry={() => void shows.refetch()}
          onOpen={(id) =>
            setSp(
              (prev) => {
                const next = new URLSearchParams(prev)
                next.set('show', id)
                next.delete('group')
                next.delete('page')
                return next
              },
              { replace: true },
            )
          }
          onPage={(p) => set('page', p === 1 ? undefined : String(p))}
        />
      ) : data.isPending ? (
        <LoadingList count={6} />
      ) : data.error ? (
        <ErrorState error={data.error} onRetry={() => void data.refetch()} />
      ) : data.data.items.length === 0 ? (
        <EmptyState title={t('video.admin.optimization.empty')} icon={SparklesIcon} />
      ) : (
        <>
          <div className="rounded-xl border">
            <Table className="md:table-fixed [&_th]:whitespace-normal">
              <TableHeader className="max-md:hidden">
                <TableRow>
                  <TableHead className="w-10">
                    <input
                      type="checkbox"
                      className="size-4 accent-primary"
                      aria-label={t('video.admin.optimization.enqueue.selectPage')}
                      checked={allOnPage}
                      disabled={pageItems.length === 0}
                      onChange={(e) => pageItems.forEach((i) => toggle(i.media_id, e.currentTarget.checked))}
                    />
                  </TableHead>
                  <TableHead className="w-[45%]">{t('video.admin.optimization.columns.titleSource')}</TableHead>
                  <TableHead className="w-[33%]">{t('video.admin.optimization.columns.reasonsProposal')}</TableHead>
                  <TableHead>{t('video.admin.optimization.columns.playback')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.data.items.map((item) => (
                  <ItemRow
                    key={item.media_id}
                    item={item}
                    usageDays={data.data.usage_days}
                    acceptLoss={acceptLoss}
                    selected={selected.has(item.media_id)}
                    onSelect={(on) => toggle(item.media_id, on)}
                  />
                ))}
              </TableBody>
            </Table>
          </div>
          <Pager
            page={data.data.page}
            perPage={data.data.per_page}
            total={data.data.total}
            onPage={(p) => set('page', p === 1 ? undefined : String(p))}
          />
        </>
      )}
    </div>
  )
}

/**
 * Soubory se staršími údaji z ffprobe: znovuprozkoumání běží na pozadí po
 * průchodu knihovnou; tady jde spustit hned, sledovat a zastavit.
 */
function IncompleteNote({ count }: { count: number }) {
  const { t } = useTranslation()
  const status = useScannerStatus()
  const reprobe = useReprobe()
  const st = status.data?.reprobe
  // Po doběhnutí znovuprozkoumání načíst seznam znovu (nové údaje).
  const qc = useQueryClient()
  const wasRunning = useRef(false)
  useEffect(() => {
    if (wasRunning.current && !st?.running) void qc.invalidateQueries({ queryKey: queryKeys.adminOptimization })
    wasRunning.current = !!st?.running
  }, [st?.running, qc])
  const run = (cancel: boolean) =>
    reprobe.mutate(cancel, {
      onSuccess: () => {
        if (!cancel) toast.success(t('video.admin.optimization.reprobe.started'))
      },
      onError: (err) => toast.error(err.message),
    })
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted-foreground">
      <span>{t('video.admin.optimization.incompleteNote', { count })}</span>
      {st?.running ? (
        <>
          <span className="inline-flex items-center gap-2">
            <span className="h-1.5 w-32 overflow-hidden rounded-full bg-muted">
              <span
                className="block h-full rounded-full bg-primary transition-all"
                style={{ width: `${st.total > 0 ? Math.round((st.done / st.total) * 100) : 0}%` }}
              />
            </span>
            <span className="tabular-nums">
              {t('video.admin.optimization.reprobe.progress', { done: st.done, total: st.total })}
            </span>
          </span>
          <Button variant="outline" size="sm" disabled={reprobe.isPending} onClick={() => run(true)}>
            {t('video.admin.optimization.reprobe.stop')}
          </Button>
        </>
      ) : status.data?.ffprobe === false ? null : (
        <Button variant="outline" size="sm" disabled={reprobe.isPending} onClick={() => run(false)}>
          <RefreshCwIcon />
          {t('video.admin.optimization.reprobe.start')}
        </Button>
      )}
    </div>
  )
}

function FilterSelect({
  label,
  value,
  onChange,
  options,
  anyLabel,
}: {
  label: string
  value: string | undefined
  onChange: (v: string | undefined) => void
  options: [string, string][]
  anyLabel: string
}) {
  return (
    <Select value={value ?? ANY} onValueChange={(v) => onChange(v === ANY ? undefined : v)}>
      <SelectTrigger className="w-auto min-w-40" aria-label={label}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={ANY}>{anyLabel}</SelectItem>
        {options.map(([v, l]) => (
          <SelectItem key={v} value={v}>
            {l}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function Summary({
  list,
  onAction,
}: {
  list: NonNullable<ReturnType<typeof useOptimization>['data']>
  onAction: (a: string | undefined) => void
}) {
  const { t } = useTranslation()
  const c = list.counts
  const cards: { action: OptimizeAction; tone: string }[] = [
    { action: 'convert', tone: 'text-primary' },
    { action: 'optional', tone: 'text-amber-600 dark:text-amber-400' },
    { action: 'review', tone: 'text-rose-600 dark:text-rose-400' },
    { action: 'none', tone: 'text-emerald-600 dark:text-emerald-400' },
  ]
  const saved = c.transcode_seconds + c.transcode_audio_seconds + c.remux_seconds
  return (
    <div className="space-y-2">
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {cards.map(({ action, tone }) => (
          <button
            key={action}
            type="button"
            onClick={() => onAction(action)}
            className="rounded-xl border p-3 text-left transition-colors hover:bg-muted/50"
          >
            <div className={cn('text-2xl font-semibold tabular-nums', tone)}>{c.action[action] ?? 0}</div>
            <div className="text-sm text-muted-foreground">{t(`video.admin.optimization.actions.${action}`)}</div>
          </button>
        ))}
      </div>
      <p className="text-sm text-muted-foreground">
        {saved > 0
          ? t('video.admin.optimization.summary', {
              size: formatBytes(c.size_bytes),
              days: list.usage_days,
              transcode: spent(c.transcode_seconds),
              other: spent(saved - c.transcode_seconds),
            })
          : t('video.admin.optimization.summaryNoUsage', {
              size: formatBytes(c.size_bytes),
              days: list.usage_days,
            })}
      </p>
    </div>
  )
}

// formatDuration(0) je „neznámá délka“; tady jde o nulový čas převodu.
function spent(seconds: number): string {
  return seconds > 0 ? formatDuration(seconds) : '0 min'
}

function titleOf(item: OptimizeItem): string {
  if (item.kind === 'episode' && item.season != null && item.episode != null) {
    return `${item.title} · ${episodeCode(item.season, item.episode)}`
  }
  return item.year ? `${item.title} (${item.year})` : item.title
}

const actionVariant: Record<OptimizeAction, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  convert: 'default',
  optional: 'secondary',
  review: 'destructive',
  none: 'outline',
}

function ItemRow({
  item,
  usageDays,
  acceptLoss,
  selected,
  onSelect,
}: {
  item: OptimizeItem
  usageDays: number
  acceptLoss: boolean
  selected: boolean
  onSelect: (on: boolean) => void
}) {
  const { t } = useTranslation()
  const plan = item.plan
  const link = item.kind === 'movie' ? `/movies/${item.movie_id}` : item.show_id ? `/shows/${item.show_id}` : undefined
  const clients = Object.keys(plan.before).filter((c) => plan.before[c] !== 'direct')
  const usage = item.usage.transcode_seconds + item.usage.transcode_audio_seconds + item.usage.remux_seconds
  // Buňky se zalamují (tabulka nesmí být širší než obrazovka); pod md se
  // řádek skládá pod sebe.
  const cell = 'whitespace-normal align-top max-md:block max-md:px-3'
  return (
    <TableRow className="max-md:flex max-md:flex-col max-md:py-2" data-state={selected ? 'selected' : undefined}>
      <TableCell className={cn(cell, 'max-md:hidden')}>
        <input
          type="checkbox"
          className="mt-1 size-4 accent-primary"
          aria-label={t('video.admin.optimization.enqueue.select', { title: titleOf(item) })}
          checked={selected}
          disabled={!selectable(item, acceptLoss)}
          onChange={(e) => onSelect(e.currentTarget.checked)}
        />
      </TableCell>
      <TableCell className={cn(cell, 'min-w-0 space-y-1')}>
        <div className="flex flex-wrap items-center gap-2">
          <input
            type="checkbox"
            className="size-4 accent-primary md:hidden"
            aria-label={t('video.admin.optimization.enqueue.select', { title: titleOf(item) })}
            checked={selected}
            disabled={!selectable(item, acceptLoss)}
            onChange={(e) => onSelect(e.currentTarget.checked)}
          />
          {link ? (
            <Link to={link} className="font-medium text-primary underline-offset-4 hover:underline">
              {titleOf(item) || t('video.admin.watching.unknownTitle')}
            </Link>
          ) : (
            <span className="font-medium">{titleOf(item)}</span>
          )}
          <Badge variant={actionVariant[plan.action]}>{t(`video.admin.optimization.actions.${plan.action}`)}</Badge>
          <ScoreBadge score={item.score} />
        </div>
        <p className="break-all text-xs text-muted-foreground">
          {item.file_path} · {item.library_name}
        </p>
        <p className="text-sm">
          {[
            item.container,
            item.video_codec?.toUpperCase(),
            item.width && item.height ? `${item.width}×${item.height}` : null,
            formatBytes(item.size_bytes),
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
        <p className="text-xs text-muted-foreground">
          {item.audio.map(trackLabel).join(', ') || '–'}
          {item.subtitles.length > 0
            ? ` · ${t('video.admin.optimization.subtitleCount', { count: item.subtitles.length })}`
            : ''}
        </p>
      </TableCell>
      <TableCell className={cn(cell, 'space-y-1.5 text-sm')}>
        {plan.reasons.length > 0 ? (
          <div className="flex flex-wrap gap-1">
            {plan.reasons.map((r) => (
              <Badge key={r} variant="outline" className="whitespace-normal font-normal">
                {t(`video.admin.optimization.reasons.${r}`, { defaultValue: r })}
              </Badge>
            ))}
          </div>
        ) : null}
        {item.force_plan ? (
          <ForceConvert item={item} forcePlan={item.force_plan} />
        ) : plan.action === 'none' ? null : (
          <Proposal item={item} />
        )}
      </TableCell>
      <TableCell className={cn(cell, 'text-xs')}>
        {clients.length === 0 ? (
          <span className="text-muted-foreground">{t('video.admin.optimization.allDirect')}</span>
        ) : (
          <ul className="space-y-0.5">
            {clients.map((c) => (
              <li key={c}>
                <span className="font-medium">{t(`video.admin.optimization.clients.${c}`, { defaultValue: c })}</span>{' '}
                <span className="text-muted-foreground">
                  {t(`video.admin.playback.modes.${plan.before[c]}`)}
                  {plan.after[c] && plan.after[c] !== plan.before[c]
                    ? ` → ${t(`video.admin.playback.modes.${plan.after[c]}`)}`
                    : ''}
                </span>
              </li>
            ))}
          </ul>
        )}
        {usage > 0 || item.usage.plays > 0 ? (
          <p className="mt-1 text-muted-foreground">
            {t('video.admin.optimization.usageLine', {
              days: usageDays,
              time: usage > 0 ? formatDuration(usage) : '–',
            })}
            {item.usage.plays > 0 ? ` · ${t('video.admin.optimization.plays', { count: item.usage.plays })}` : ''}
          </p>
        ) : null}
      </TableCell>
    </TableRow>
  )
}

/** „Převést i tak“ u souboru k ruční kontrole: náhled plánu a potvrzení ztráty. */
function ForceConvert({ item, forcePlan }: { item: OptimizeItem; forcePlan: OptimizePlan }) {
  const { t } = useTranslation()
  const enqueue = useEnqueueOptimization()
  const [open, setOpen] = useState(false)
  return (
    <div className="space-y-1.5 rounded-md border border-dashed p-2">
      <p className="text-xs font-medium">{t('video.admin.optimization.force.preview')}</p>
      <Proposal item={item} plan={forcePlan} />
      <Button size="sm" variant="outline" disabled={enqueue.isPending} onClick={() => setOpen(true)}>
        <ListPlusIcon />
        {t('video.admin.optimization.force.button')}
      </Button>
      <ForceDialog
        open={open}
        onOpenChange={setOpen}
        title={t('video.admin.optimization.force.title', { title: titleOf(item) })}
        reasons={forcePlan.reasons}
        onConfirm={() =>
          enqueue.mutate(
            { filters: {}, media_ids: [item.media_id], accept_loss: true },
            {
              onSuccess: (res) =>
                toast.success(t('video.admin.optimization.enqueue.done', { count: res.queued }), {
                  description: skippedText(res, t),
                }),
              onError: (err) => toast.error(err.message),
            },
          )
        }
      />
    </div>
  )
}

/** Potvrzení „Převést i tak“: co se při převodu ztratí a že jde vrátit. */
function ForceDialog({
  open,
  onOpenChange,
  title,
  reasons,
  onConfirm,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  /** Důvody plánu; bez nich (hromadně) se ukážou všechny možné ztráty. */
  reasons?: string[]
  onConfirm: () => void
}) {
  const { t } = useTranslation()
  const show = (r: string) => !reasons || reasons.includes(r)
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-2">
              <p>{t(reasons ? 'video.admin.optimization.force.text' : 'video.admin.optimization.force.textMany')}</p>
              <ul className="list-disc space-y-1 pl-5">
                {show('image_subs') ? <li>{t('video.admin.optimization.force.imageSubs')}</li> : null}
                {show('surround_71') ? <li>{t('video.admin.optimization.force.surround')}</li> : null}
                {show('video_codec') || !reasons ? <li>{t('video.admin.optimization.force.video')}</li> : null}
              </ul>
              <p>
                {t('video.admin.optimization.force.original')}
                {reasons ? '' : ` ${t('video.admin.optimization.force.skipNoProbe')}`}
              </p>
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={onConfirm}>
            {t('video.admin.optimization.force.confirm')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function Proposal({ item, plan = item.plan }: { item: OptimizeItem; plan?: OptimizePlan }) {
  const { t } = useTranslation()
  const audio = plan.audio
    .map((a) => {
      const ch = a.channels >= 6 ? `${a.channels - 1}.1` : a.channels === 1 ? 'mono' : '2.0'
      const lang = a.language ? ` ${languageName(a.language) || a.language}` : ''
      const how = a.op === 'copy' ? '' : ` (${t(a.added ? 'video.admin.optimization.audioAdded' : 'video.admin.optimization.audioConverted')})`
      return `${a.codec.toUpperCase()} ${ch}${lang}${how}`
    })
    .join(', ')
  const subsIn = plan.subtitles.filter((s) => s.op === 'mov_text').length
  const subsOut = plan.subtitles.filter((s) => s.op === 'extract').length
  const subsSup = plan.subtitles.filter((s) => s.op === 'extract_sup').length
  return (
    <div className="space-y-0.5">
      <div>
        {plan.video.op === 'encode'
          ? t('video.admin.optimization.videoEncode', { width: plan.video.width, height: plan.video.height })
          : t('video.admin.optimization.videoCopy')}
        {plan.video.deinterlace ? `, ${t('video.admin.optimization.deinterlace')}` : ''}
        {plan.video.tone_map ? `, ${t('video.admin.optimization.toneMap')}` : ''}
      </div>
      <div className="text-xs text-muted-foreground">{audio}</div>
      {subsIn > 0 ? (
        <div className="text-xs text-muted-foreground">{t('video.admin.optimization.subsEmbed', { count: subsIn })}</div>
      ) : null}
      {subsOut > 0 ? (
        <div className="text-xs text-muted-foreground">{t('video.admin.optimization.subsExtract', { count: subsOut })}</div>
      ) : null}
      {subsSup > 0 ? (
        <div className="text-xs text-muted-foreground">{t('video.admin.optimization.subsSup', { count: subsSup })}</div>
      ) : null}
      {plan.lossy.length > 0 ? (
        <div className="text-xs text-amber-700 dark:text-amber-400">
          {plan.lossy.map((l) => t(`video.admin.optimization.lossy.${l}`, { defaultValue: l })).join(', ')}
        </div>
      ) : null}
      <div className="text-xs text-muted-foreground">
        {plan.video.op === 'encode'
          ? t('video.admin.optimization.sizeUnknown')
          : plan.added_bytes
            ? t('video.admin.optimization.sizeAdded', { size: formatBytes(plan.added_bytes) })
            : null}
      </div>
    </div>
  )
}

/** Doporučení po seriálech: díly k převodu, velikost a zařazení celého seriálu. */
function ShowsView({
  filters,
  data,
  pending,
  error,
  usageDays,
  onRetry,
  onOpen,
  onPage,
}: {
  filters: OptimizeFilters
  data: ReturnType<typeof useOptimizationShows>['data']
  pending: boolean
  error: Error | null
  usageDays: number
  onRetry: () => void
  onOpen: (id: string) => void
  onPage: (p: number) => void
}) {
  const { t } = useTranslation()
  const enqueue = useEnqueueOptimization()
  if (pending) return <LoadingList count={6} />
  if (error) return <ErrorState error={error} onRetry={onRetry} />
  if (!data || data.items.length === 0) return <EmptyState title={t('video.admin.optimization.group.empty')} icon={SparklesIcon} />
  const run = (show: OptimizeShow) =>
    enqueue.mutate(
      { filters: { ...filters, show: show.show_id }, all: true },
      {
        onSuccess: (res) =>
          toast.success(t('video.admin.optimization.enqueue.done', { count: res.queued }), {
            description: skippedText(res, t),
          }),
        onError: (err) => toast.error(err.message),
      },
    )
  return (
    <>
      <div className="rounded-xl border">
        <Table className="md:table-fixed [&_td]:whitespace-normal [&_th]:whitespace-normal">
          <TableHeader>
            <TableRow>
              <TableHead>{t('video.admin.optimization.group.columns.show')}</TableHead>
              <TableHead className="w-24 text-right">{t('video.admin.optimization.group.columns.episodes')}</TableHead>
              <TableHead className="w-28 text-right">{t('video.admin.optimization.group.columns.toConvert')}</TableHead>
              <TableHead className="w-28 text-right">
                {t('video.admin.optimization.columns.usage', { days: usageDays })}
              </TableHead>
              <TableHead className="w-24 text-right">{t('video.admin.optimization.columns.size')}</TableHead>
              <TableHead className="w-48 text-right">{t('video.admin.optimization.queue.actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data.items.map((show) => (
              <TableRow key={show.show_id} className="align-top">
                <TableCell>
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      className="font-medium text-primary underline-offset-4 hover:underline"
                      onClick={() => onOpen(show.show_id)}
                    >
                      {show.title || t('video.admin.watching.unknownTitle')}
                    </button>
                    <ScoreBadge score={show.score} />
                  </div>
                  <p className="text-xs text-muted-foreground">{show.library_name}</p>
                </TableCell>
                <TableCell className="text-right text-sm tabular-nums">{show.files}</TableCell>
                <TableCell className="text-right text-sm tabular-nums">
                  {show.to_convert}
                  {show.queued > 0 ? (
                    <div className="text-xs text-muted-foreground">
                      {t('video.admin.optimization.group.queued', { n: show.queued })}
                    </div>
                  ) : null}
                </TableCell>
                <TableCell className="text-right text-sm tabular-nums">
                  {show.transcode_seconds > 0 ? formatDuration(show.transcode_seconds) : '–'}
                </TableCell>
                <TableCell className="text-right text-sm tabular-nums">{formatBytes(show.size_bytes)}</TableCell>
                <TableCell className="text-right">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={show.to_convert === 0 || enqueue.isPending}
                    onClick={() => run(show)}
                  >
                    <ListPlusIcon />
                    {t('video.admin.optimization.group.enqueue', { n: show.to_convert })}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <Pager
        page={data.page}
        perPage={data.per_page}
        total={data.total}
        label={t('video.admin.optimization.group.total', { count: data.total })}
        onPage={onPage}
      />
    </>
  )
}

/** Kolik souborů zařadí „vše podle filtru“ (počty nezohledňují filtr akce). */
function enqueueable(counts: Partial<Record<OptimizeAction, number>>, action: OptimizeFilters['action']): number {
  const convert = counts.convert ?? 0
  const optional = counts.optional ?? 0
  switch (action) {
    case 'convert':
      return convert
    case 'optional':
      return optional
    case 'review':
      // „Převést i tak“; soubory bez údajů server přeskočí.
      return counts.review ?? 0
    case 'none':
      return 0
    default:
      return convert + optional
  }
}

/** Zařazení vybraných souborů nebo všech podle filtru do fronty převodů. */
function EnqueueBar({
  filters,
  selected,
  filtered,
  acceptLoss,
  onDone,
}: {
  filters: OptimizeFilters
  selected: string[]
  filtered: number
  /** Filtr „K ruční kontrole“: zařadit „i tak“, se souhlasem se ztrátou. */
  acceptLoss: boolean
  onDone: () => void
}) {
  const { t } = useTranslation()
  const enqueue = useEnqueueOptimization()
  const [confirm, setConfirm] = useState<'selected' | 'all' | null>(null)
  const count = confirm === 'selected' ? selected.length : filtered

  const run = (all: boolean) =>
    enqueue.mutate(
      { filters, media_ids: all ? [] : selected, all, accept_loss: acceptLoss },
      {
        onSuccess: (res) => {
          toast.success(t('video.admin.optimization.enqueue.done', { count: res.queued }), {
            description: skippedText(res, t),
          })
          onDone()
        },
        onError: (err) => toast.error(err.message),
      },
    )

  return (
    <div className="flex flex-wrap items-center gap-2 rounded-xl border bg-muted/30 p-2 text-sm">
      <span className="px-1 text-muted-foreground">
        {t('video.admin.optimization.enqueue.selected', { count: selected.length })}
      </span>
      <Button size="sm" disabled={selected.length === 0 || enqueue.isPending} onClick={() => setConfirm('selected')}>
        <ListPlusIcon />
        {t(acceptLoss ? 'video.admin.optimization.force.selectedButton' : 'video.admin.optimization.enqueue.selectedButton')}
      </Button>
      <Button size="sm" variant="outline" disabled={filtered === 0 || enqueue.isPending} onClick={() => setConfirm('all')}>
        {t(acceptLoss ? 'video.admin.optimization.force.allButton' : 'video.admin.optimization.enqueue.allButton', {
          count: filtered,
        })}
      </Button>
      {acceptLoss ? (
        <ForceDialog
          open={confirm !== null}
          onOpenChange={(open) => !open && setConfirm(null)}
          title={t('video.admin.optimization.force.titleMany', { count })}
          onConfirm={() => run(confirm === 'all')}
        />
      ) : null}
      <AlertDialog open={confirm !== null && !acceptLoss} onOpenChange={(open) => !open && setConfirm(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('video.admin.optimization.enqueue.confirmTitle', { count })}</AlertDialogTitle>
            <AlertDialogDescription>{t('video.admin.optimization.enqueue.confirmText')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => run(confirm === 'all')}>
              {t('video.admin.optimization.enqueue.confirmButton')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function skippedText(res: OptimizeEnqueueResult, t: TFunction): string | undefined {
  const parts = Object.entries(res.skipped)
    .filter(([, n]) => n)
    .map(([reason, n]) => t(`video.admin.optimization.enqueue.skipped.${reason}`, { count: n, defaultValue: `${reason}: ${n}` }))
  return parts.length ? parts.join(', ') : undefined
}
