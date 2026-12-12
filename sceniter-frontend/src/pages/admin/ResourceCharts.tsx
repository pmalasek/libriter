import { useState, type PointerEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { CpuIcon, MemoryStickIcon, NetworkIcon, type LucideIcon } from 'lucide-react'
import { currentLanguage, formatBytes, type ResourceHistory, type ResourcePeriod, type ResourceSample } from 'sceniter-shared'
import { useAdminResources } from '@/api/hooks'

const periods = ['live', 'today', 'week', 'month', 'year'] as const
type Metric = Exclude<keyof ResourceSample, 'at'>
type Line = { key: Metric; color: string; label?: string }

function percent(value: number) {
  return `${value.toLocaleString(currentLanguage(), { maximumFractionDigits: 1 })} %`
}

function speed(value: number) {
  const scale = value >= 1e6 ? 1e6 : value >= 1000 ? 1000 : 1
  const unit = scale === 1e6 ? 'MB/s' : scale === 1000 ? 'kB/s' : 'B/s'
  return `${(value / scale).toLocaleString(currentLanguage(), { maximumFractionDigits: 1 })} ${unit}`
}

function stamp(at: number, step: number, axis = false) {
  const date = new Date(at)
  const locale = currentLanguage()
  if (step >= 86_400_000) {
    return date.toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
  }
  const day = date.toLocaleDateString(locale, { day: 'numeric', month: 'short' })
  const time = date.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit', second: step < 60_000 && !axis ? '2-digit' : undefined })
  if (step < 3_600_000) return time
  return axis ? day : `${day} · ${time}`
}

interface ChartProps {
  data: ResourceHistory
  selected?: number
  select: (index?: number) => void
  title: string
  icon: LucideIcon
  lines: Line[]
  format: (value: number) => string
  total?: number
}

function Chart({ data, selected, select, title, icon: Icon, lines, format, total }: ChartProps) {
  const { samples, from, to, step } = data
  const index = Math.min(selected ?? samples.length - 1, samples.length - 1)
  const point = samples[index]
  const max = Math.max(1, total ?? 0, ...samples.flatMap(p => lines.map(l => p[l.key] ?? 0)))
  const x = (at: number) => 100 * Math.max(0, (at - from) / Math.max(1, to - from))
  const y = (value: number) => 100 - 100 * value / max
  // S neúplnou historií neodpovídá poloha na časové ose pořadí bodu.
  function selectTime(e: PointerEvent<HTMLInputElement>) {
    const rect = e.currentTarget.getBoundingClientRect()
    const at = from + (to - from) * (e.clientX - rect.left) / rect.width
    select(samples.reduce((best, p, i) => Math.abs(p.at - at) < Math.abs(samples[best].at - at) ? i : best, 0))
  }

  return (
    <div className="glass inset-shadow-glass min-w-0 rounded-2xl p-4 ring-1 ring-glass-edge">
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <h3 className="flex items-center gap-1.5 font-medium text-foreground"><Icon className="size-4" />{title}</h3>
        <span className="tabular-nums">{stamp(point.at, step)}</span>
      </div>
      <div className="my-2 flex min-h-11 flex-wrap items-end gap-x-5 tabular-nums">
        {lines.map(({ key, color, label }) => (
          <div key={key}>
            {label && <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <span className="size-2 rounded-full" style={{ backgroundColor: color }} />{label}
            </div>}
            <span className={label ? 'text-base font-semibold' : 'text-2xl font-semibold'}>
              {point[key] === undefined ? '—' : format(point[key])}
            </span>
          </div>
        ))}
      </div>
      <div className="flex justify-between text-xs text-muted-foreground">
        <span>{format(max)}</span>
      </div>
      <div className="relative my-1 h-24 rounded-sm focus-within:ring-2 focus-within:ring-ring">
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="size-full overflow-visible" aria-hidden="true">
          {[0, 50, 100].map(level => (
            <line key={level} x2="100" y1={level} y2={level} stroke="currentColor" opacity=".14" vectorEffect="non-scaling-stroke" />
          ))}
          {lines.map(({ key, color }) => {
            let path = ''
            let last = -Infinity
            const isolated: ResourceSample[] = []
            for (const [i, p] of samples.entries()) {
              const value = p[key]
              if (value === undefined) continue
              // Při výpadku měření nepřemosťujeme mezeru spojnicí.
              const gap = p.at - last > step * 1.5
              const next = samples[i + 1]
              if (gap && (next?.[key] === undefined || next.at - p.at > step * 1.5)) isolated.push(p)
              path += `${gap ? 'M' : 'L'}${x(p.at)},${y(value)} `
              last = p.at
            }
            return (
              <g key={key} stroke={color} fill="none" strokeLinecap="round" strokeLinejoin="round">
                <path d={path} strokeWidth="2" vectorEffect="non-scaling-stroke" />
                {isolated.map(p => <path key={p.at} d={`M${x(p.at)},${y(p[key]!)}h0`} strokeWidth="4" vectorEffect="non-scaling-stroke" />)}
              </g>
            )
          })}
        </svg>
        <div className="absolute inset-y-0 border-l border-foreground/30" style={{ left: `${x(point.at)}%` }} />
        {lines.map(({ key, color }) => point[key] !== undefined && (
          <span key={key} className="absolute size-2 -translate-1/2 rounded-full ring-2 ring-background"
            style={{ backgroundColor: color, left: `${x(point.at)}%`, top: `${y(point[key])}%` }} />
        ))}
        <input type="range" min={0} max={samples.length - 1} value={index} aria-label={title}
          aria-valuetext={[stamp(point.at, step), ...lines.map(l => `${l.label ?? ''} ${point[l.key] === undefined ? '—' : format(point[l.key]!)}`)].join(', ')}
          className="absolute inset-0 size-full cursor-crosshair opacity-0"
          onChange={e => select(e.target.valueAsNumber)}
          onPointerDown={e => { e.preventDefault(); selectTime(e) }}
          onPointerMove={selectTime}
          onPointerLeave={e => { if (e.pointerType === 'mouse') select() }}
          onBlur={() => select()} />
      </div>
      <div className="flex justify-between text-xs tabular-nums text-muted-foreground">
        <span>{stamp(from, step, true)}</span><span>{stamp(to, step, true)}</span>
      </div>
    </div>
  )
}

export function ResourceCharts() {
  const { t } = useTranslation()
  const [period, setPeriod] = useState<ResourcePeriod>('live')
  const [selected, select] = useState<number>()
  const { data, isError } = useAdminResources(period)
  const title = t('video.admin.resources.title')
  const interval = { live: '5 s', today: '5 min', week: '1 h', month: '3 h', year: '24 h' }[period]
  const unavailable = isError || data?.scope === 'unavailable'
  const props = { selected, select }
  return (
    <section className="grid gap-3" aria-label={title}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="font-heading text-lg font-semibold">{title}</h2>
          {data && !unavailable && <p className="text-xs text-muted-foreground">
            {data.scope === 'container' ? t('video.admin.resources.container') : t('video.admin.resources.host')}
            {' · '}{period === 'live' ? '5 min / 5 s' : t('video.admin.resources.average', { interval })}
          </p>}
        </div>
        <div role="group" aria-label={title} className="flex flex-wrap gap-1 rounded-2xl bg-foreground/6 p-1">
          {periods.map(p => (
            <button type="button" key={p} aria-pressed={p === period}
              className="rounded-xl px-3 py-1.5 text-sm font-medium text-muted-foreground hover:text-foreground aria-pressed:bg-background aria-pressed:text-primary aria-pressed:shadow-sm"
              onClick={() => { select(undefined); setPeriod(p) }}>
              {t(`video.admin.resources.${p}`)}
            </button>
          ))}
        </div>
      </div>
      {unavailable || !data?.samples.length ? (
        <p className="text-sm text-muted-foreground">
          {unavailable ? t('video.admin.resources.unavailable') : data ? t('video.admin.resources.waiting') : t('common.loading')}
        </p>
      ) : (
        <div className="grid gap-3 lg:grid-cols-3">
          <Chart {...props} data={data} title="CPU" icon={CpuIcon} lines={[{ key: 'cpu_percent', color: 'var(--chart-1)' }]} total={100} format={percent} />
          <Chart {...props} data={data} title={t('video.admin.resources.memory')} icon={MemoryStickIcon}
            lines={[{ key: 'memory_bytes', color: 'var(--chart-3)' }]} total={data.memory_total} format={formatBytes} />
          <Chart {...props} data={data} title={t('video.admin.resources.network')} icon={NetworkIcon} format={speed} lines={[
            { key: 'rx_bytes_sec', color: 'var(--chart-4)', label: t('video.admin.resources.received') },
            { key: 'tx_bytes_sec', color: 'var(--chart-5)', label: t('video.admin.resources.sent') },
          ]} />
        </div>
      )}
    </section>
  )
}
