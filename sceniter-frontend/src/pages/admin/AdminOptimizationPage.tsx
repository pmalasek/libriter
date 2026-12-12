import { ChevronLeftIcon, ChevronRightIcon, SparklesIcon } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import {
  episodeCode,
  formatBytes,
  formatDuration,
  languageName,
  type OptimizeAction,
  type OptimizeFilters,
  type OptimizeGoal,
  type OptimizeItem,
  type OptimizeTrack,
} from 'sceniter-shared'
import { EmptyState } from 'core-web/src/components/EmptyState'
import { ErrorState } from 'core-web/src/components/ErrorState'
import { LoadingList } from 'core-web/src/components/LoadingList'
import { Badge } from 'core-web/src/components/ui/badge'
import { Button } from 'core-web/src/components/ui/button'
import { Input } from 'core-web/src/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'core-web/src/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'core-web/src/components/ui/table'
import { cn } from 'core-web/src/lib/utils'
import { useAdminLibraries, useOptimization } from '@/api/hooks'

const ANY = 'any'
const GOALS: OptimizeGoal[] = ['both', 'compatibility', 'space']
const ACTIONS = ['todo', 'convert', 'optional', 'review', 'none', 'all'] as const
const OPERATIONS = ['encode', 'remux', 'audio', 'subtitles'] as const
const PRIORITIES = ['transcode', 'audio', 'remux', 'space'] as const

/** Filtry ze search params (sdílitelná adresa, zpět v prohlížeči). */
function readFilters(sp: URLSearchParams): OptimizeFilters {
  const get = (k: string) => sp.get(k) || undefined
  const surround = sp.get('surround')
  return {
    goal: get('goal') as OptimizeGoal | undefined,
    library: get('library'),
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
 * Optimalizace knihovny: které soubory převést do cílového formátu (MP4,
 * H.264, AAC stereo + původní 5.1), proč a co to ušetří. Jen čtení –
 * zařazení do fronty převodů je samostatný krok.
 */
export function AdminOptimizationPage() {
  const { t } = useTranslation()
  const [sp, setSp] = useSearchParams()
  const filters = useMemo(() => readFilters(sp), [sp])
  const page = Math.max(1, Number(sp.get('page')) || 1)
  const data = useOptimization(filters, page)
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

  const goal = filters.goal ?? 'both'

  return (
    <div className="space-y-4">
      <p className="max-w-3xl text-sm text-muted-foreground">{t('video.admin.optimization.intro')}</p>

      <nav className="inline-flex rounded-lg bg-muted p-1" aria-label={t('video.admin.optimization.goal')}>
        {GOALS.map((g) => (
          <button
            key={g}
            type="button"
            onClick={() => set('goal', g === 'both' ? undefined : g)}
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

      {data.data ? <Summary list={data.data} onAction={(a) => set('action', a)} /> : null}

      <div className="flex flex-wrap items-center gap-2">
        <FilterSelect
          label={t('video.admin.playback.library')}
          value={filters.library}
          onChange={(v) => set('library', v)}
          options={(libraries.data ?? []).map((l) => [l.id, l.name])}
          anyLabel={t('video.admin.playback.allLibraries')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.kind')}
          value={filters.kind}
          onChange={(v) => set('kind', v)}
          options={[
            ['movie', t('video.admin.optimization.kinds.movie')],
            ['episode', t('video.admin.optimization.kinds.episode')],
          ]}
          anyLabel={t('video.admin.optimization.kinds.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.action')}
          value={filters.action === 'todo' ? undefined : filters.action}
          onChange={(v) => set('action', v)}
          options={ACTIONS.filter((a) => a !== 'todo').map((a) => [a, t(`video.admin.optimization.actions.${a}`)])}
          anyLabel={t('video.admin.optimization.actions.todo')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.operation')}
          value={filters.operation}
          onChange={(v) => set('operation', v)}
          options={OPERATIONS.map((o) => [o, t(`video.admin.optimization.operations.${o}`)])}
          anyLabel={t('video.admin.optimization.operations.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.priority')}
          value={filters.priority}
          onChange={(v) => set('priority', v)}
          options={PRIORITIES.map((p) => [p, t(`video.admin.optimization.priorities.${p}`)])}
          anyLabel={t('video.admin.optimization.priorities.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.client')}
          value={filters.client}
          onChange={(v) => set('client', v)}
          options={(data.data?.clients ?? []).map((c) => [c, t(`video.admin.optimization.clients.${c}`, { defaultValue: c })])}
          anyLabel={t('video.admin.optimization.clients.any')}
        />
        <FilterSelect
          label={t('video.admin.optimization.filters.surround')}
          value={filters.surround === undefined ? undefined : filters.surround ? '1' : '0'}
          onChange={(v) => set('surround', v)}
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
            if (e.key === 'Enter') set('q', e.currentTarget.value.trim())
          }}
          onBlur={(e) => set('q', e.currentTarget.value.trim())}
        />
      </div>

      {data.isPending ? (
        <LoadingList count={6} />
      ) : data.error ? (
        <ErrorState error={data.error} onRetry={() => void data.refetch()} />
      ) : data.data.items.length === 0 ? (
        <EmptyState title={t('video.admin.optimization.empty')} icon={SparklesIcon} />
      ) : (
        <>
          {data.data.incomplete > 0 ? (
            <p className="text-sm text-muted-foreground">
              {t('video.admin.optimization.incompleteNote', { count: data.data.incomplete })}
            </p>
          ) : null}
          <div className="rounded-xl border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="min-w-56">{t('video.admin.optimization.columns.title')}</TableHead>
                  <TableHead className="min-w-44">{t('video.admin.optimization.columns.source')}</TableHead>
                  <TableHead className="min-w-48">{t('video.admin.optimization.columns.reasons')}</TableHead>
                  <TableHead className="min-w-48">{t('video.admin.optimization.columns.proposal')}</TableHead>
                  <TableHead className="min-w-48">{t('video.admin.optimization.columns.playback')}</TableHead>
                  <TableHead className="w-28 text-right">
                    {t('video.admin.optimization.columns.usage', { days: data.data.usage_days })}
                  </TableHead>
                  <TableHead className="w-24 text-right">{t('video.admin.optimization.columns.size')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.data.items.map((item) => (
                  <ItemRow key={item.media_id} item={item} />
                ))}
              </TableBody>
            </Table>
          </div>
          <Pager
            page={data.data.page}
            pages={Math.max(1, Math.ceil(data.data.total / data.data.per_page))}
            total={data.data.total}
            onPage={(p) => set('page', p === 1 ? undefined : String(p))}
          />
        </>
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

function ItemRow({ item }: { item: OptimizeItem }) {
  const { t } = useTranslation()
  const plan = item.plan
  const link = item.kind === 'movie' ? `/movies/${item.movie_id}` : item.show_id ? `/shows/${item.show_id}` : undefined
  const clients = Object.keys(plan.before).filter((c) => plan.before[c] !== 'direct')
  const usage = item.usage.transcode_seconds + item.usage.transcode_audio_seconds + item.usage.remux_seconds
  return (
    <TableRow className="align-top">
      <TableCell>
        <div className="flex flex-wrap items-center gap-2">
          {link ? (
            <Link to={link} className="font-medium text-primary underline-offset-4 hover:underline">
              {titleOf(item) || t('video.admin.watching.unknownTitle')}
            </Link>
          ) : (
            <span className="font-medium">{titleOf(item)}</span>
          )}
          <Badge variant={actionVariant[plan.action]}>{t(`video.admin.optimization.actions.${plan.action}`)}</Badge>
        </div>
        <p className="break-all text-xs text-muted-foreground">{item.file_path}</p>
        <p className="text-xs text-muted-foreground">{item.library_name}</p>
      </TableCell>
      <TableCell className="text-sm">
        <div>
          {[item.container, item.video_codec?.toUpperCase(), item.width && item.height ? `${item.width}×${item.height}` : null]
            .filter(Boolean)
            .join(' · ')}
        </div>
        <div className="text-xs text-muted-foreground">{item.audio.map(trackLabel).join(', ') || '–'}</div>
        {item.subtitles.length > 0 ? (
          <div className="text-xs text-muted-foreground">
            {t('video.admin.optimization.subtitleCount', { count: item.subtitles.length })}
          </div>
        ) : null}
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {plan.reasons.map((r) => (
            <Badge key={r} variant="outline" className="font-normal">
              {t(`video.admin.optimization.reasons.${r}`, { defaultValue: r })}
            </Badge>
          ))}
        </div>
      </TableCell>
      <TableCell className="text-sm">{plan.action === 'none' ? '–' : <Proposal item={item} />}</TableCell>
      <TableCell className="text-xs">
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
      </TableCell>
      <TableCell className="text-right tabular-nums text-sm">
        {usage > 0 ? formatDuration(usage) : '–'}
        {item.usage.plays > 0 ? (
          <div className="text-xs text-muted-foreground">
            {t('video.admin.optimization.plays', { count: item.usage.plays })}
          </div>
        ) : null}
      </TableCell>
      <TableCell className="text-right tabular-nums text-sm">{formatBytes(item.size_bytes)}</TableCell>
    </TableRow>
  )
}

function Proposal({ item }: { item: OptimizeItem }) {
  const { t } = useTranslation()
  const plan = item.plan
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
  return (
    <div className="space-y-0.5">
      <div>
        {plan.video.op === 'encode'
          ? t('video.admin.optimization.videoEncode', { width: plan.video.width, height: plan.video.height })
          : t('video.admin.optimization.videoCopy')}
        {plan.video.deinterlace ? `, ${t('video.admin.optimization.deinterlace')}` : ''}
      </div>
      <div className="text-xs text-muted-foreground">{audio}</div>
      {subsIn > 0 ? (
        <div className="text-xs text-muted-foreground">{t('video.admin.optimization.subsEmbed', { count: subsIn })}</div>
      ) : null}
      {subsOut > 0 ? (
        <div className="text-xs text-muted-foreground">{t('video.admin.optimization.subsExtract', { count: subsOut })}</div>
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

function Pager({ page, pages, total, onPage }: { page: number; pages: number; total: number; onPage: (p: number) => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex items-center justify-between gap-2 text-sm">
      <span className="text-muted-foreground">{t('video.admin.optimization.total', { count: total })}</span>
      <div className="flex items-center gap-2">
        <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => onPage(page - 1)}>
          <ChevronLeftIcon />
          {t('video.admin.optimization.prev')}
        </Button>
        <span className="tabular-nums">{t('video.admin.optimization.pageOf', { page, pages })}</span>
        <Button variant="outline" size="sm" disabled={page >= pages} onClick={() => onPage(page + 1)}>
          {t('video.admin.optimization.next')}
          <ChevronRightIcon />
        </Button>
      </div>
    </div>
  )
}
