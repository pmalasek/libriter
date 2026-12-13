import { ChevronLeftIcon, ChevronRightIcon, GaugeIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatDuration, type OptimizeScore } from 'sceniter-shared'
import { Button } from 'core-web/src/components/ui/button'

/** Stránkování seznamů Optimalizace (počet, předchozí, další). */
export function Pager({
  page,
  perPage,
  total,
  label,
  onPage,
}: {
  page: number
  perPage: number
  total: number
  /** Popisek počtu (výchozí „N souborů“). */
  label?: string
  onPage: (p: number) => void
}) {
  const { t } = useTranslation()
  const pages = Math.max(1, Math.ceil(total / Math.max(1, perPage)))
  return (
    <div className="flex items-center justify-between gap-2 text-sm">
      <span className="text-muted-foreground">{label ?? t('video.admin.optimization.total', { count: total })}</span>
      {pages > 1 ? (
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
      ) : null}
    </div>
  )
}

/**
 * Priorita převodu (přínos / cena); v popisku rozpad – proč je soubor
 * důležitý a jak dlouho převod potrvá.
 */
export function ScoreBadge({ score }: { score: number | OptimizeScore }) {
  const { t } = useTranslation()
  const s = typeof score === 'number' ? { value: score, benefit: 0, cost: 0, factors: [] } : score
  if (s.value <= 0) return null
  const lines =
    typeof score === 'number'
      ? []
      : [
          ...s.factors.map((f) => t(`video.admin.optimization.score.factors.${f}`)),
          t('video.admin.optimization.score.cost', { time: formatDuration(s.cost) }),
        ]
  return (
    <span
      className="inline-flex items-center gap-1 rounded-md bg-muted px-1.5 py-0.5 text-xs font-medium tabular-nums text-muted-foreground"
      title={[t('video.admin.optimization.score.hint'), ...lines].join('\n')}
    >
      <GaugeIcon className="size-3" />
      {t('video.admin.optimization.score.label', { value: formatScore(s.value) })}
    </span>
  )
}

function formatScore(v: number): string {
  if (v >= 10_000) return `${Math.round(v / 1000)}k`
  if (v >= 1000) return `${(v / 1000).toFixed(1)}k`
  return String(Math.round(v))
}
