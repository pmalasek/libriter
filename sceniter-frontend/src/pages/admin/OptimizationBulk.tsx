import { XIcon } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { OptimizeBulkAction, OptimizeBulkRequest, OptimizeBulkStatus } from 'sceniter-shared'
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
import { cn } from 'core-web/src/lib/utils'
import { useCancelOptimizationBulk, useOptimizationBulk } from '@/api/hooks'

/**
 * Výběr pro hromadnou akci: vyjmenované úlohy, nebo všechny podle filtru
 * (i ty na dalších stránkách).
 */
export type Selection = { all: false; ids: Set<string> } | { all: true }

/** Průběh poslední hromadné akce: postup, zastavení, výsledek a chyby. */
export function BulkProgress({ bulk }: { bulk?: OptimizeBulkStatus }) {
  const { t } = useTranslation()
  const cancel = useCancelOptimizationBulk()
  const [hidden, setHidden] = useState<string | null>(null)
  if (!bulk || hidden === bulk.started_at) return null
  const processed = bulk.done + bulk.skipped + bulk.failed
  const pct = bulk.total ? Math.round((processed / bulk.total) * 100) : 100
  const action = t(`video.admin.optimization.jobActions.${bulk.action}`, { defaultValue: bulk.action })
  return (
    <div
      className={cn(
        'space-y-2 rounded-xl border p-3 text-sm',
        bulk.failed > 0 && !bulk.running ? 'border-destructive/40 bg-destructive/5' : 'bg-muted/30',
      )}
      role="status"
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="font-medium">
          {bulk.running
            ? t('video.admin.optimization.bulk.running', { action, done: processed, total: bulk.total })
            : bulk.cancelled
              ? t('video.admin.optimization.bulk.cancelled', { action, done: processed, total: bulk.total })
              : t('video.admin.optimization.bulk.finished', { action })}
        </span>
        <span className="text-muted-foreground tabular-nums">
          {t('video.admin.optimization.bulk.result', { done: bulk.done, skipped: bulk.skipped, failed: bulk.failed })}
        </span>
        <span className="flex-1" />
        {bulk.running ? (
          <Button variant="outline" size="sm" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
            {t('video.admin.optimization.bulk.stop')}
          </Button>
        ) : (
          <Button
            variant="ghost"
            size="icon"
            className="size-7"
            aria-label={t('common.close')}
            onClick={() => setHidden(bulk.started_at)}
          >
            <XIcon />
          </Button>
        )}
      </div>
      <div className="h-1.5 overflow-hidden rounded-full bg-muted">
        <div className="h-full rounded-full bg-primary transition-all" style={{ width: `${pct}%` }} />
      </div>
      {bulk.errors.length > 0 ? (
        <ul className="space-y-0.5 text-xs text-destructive">
          {bulk.errors.map((e) => (
            <li key={e.job_id} className="wrap-anywhere">
              {e.title ? `${e.title}: ` : ''}
              {e.error}
            </li>
          ))}
          {bulk.failed > bulk.errors.length ? (
            <li>{t('video.admin.optimization.bulk.moreErrors', { count: bulk.failed - bulk.errors.length })}</li>
          ) : null}
        </ul>
      ) : null}
    </div>
  )
}

/**
 * Lišta výběru: počet (a velikost), akce, zrušení výběru. Akce s potvrzením
 * se ptají dialogem; dávku pak provede server na pozadí.
 */
export function BulkBar({
  count,
  size,
  actions,
  confirm,
  running,
  request,
  onDone,
}: {
  count: number
  /** Velikost výběru (originály); bez ní se neukazuje. */
  size?: string
  actions: { action: OptimizeBulkAction; icon: typeof XIcon; destructive?: boolean }[]
  /** Akce, které se před spuštěním potvrzují. */
  confirm: OptimizeBulkAction[]
  /** Jiná dávka běží – akce nejdou spustit. */
  running: boolean
  request: (action: OptimizeBulkAction) => OptimizeBulkRequest
  onDone: () => void
}) {
  const { t } = useTranslation()
  const bulk = useOptimizationBulk()
  const [asking, setAsking] = useState<OptimizeBulkAction | null>(null)
  if (count === 0) return null

  const run = (action: OptimizeBulkAction) =>
    bulk.mutate(request(action), {
      onSuccess: (res) => {
        toast.success(t('video.admin.optimization.bulk.started', { count: res.total }))
        onDone()
      },
      onError: (err) => toast.error(err.message),
    })

  return (
    <div className="sticky top-2 z-10 flex flex-wrap items-center gap-2 rounded-xl border bg-background/95 p-2 text-sm shadow-sm backdrop-blur">
      <span className="px-1 font-medium">
        {t('video.admin.optimization.bulk.selected', { count })}
        {size ? <span className="font-normal text-muted-foreground"> · {size}</span> : null}
      </span>
      {actions.map(({ action, icon: Icon, destructive }) => (
        <Button
          key={action}
          size="sm"
          variant={destructive ? 'destructive' : 'outline'}
          disabled={running || bulk.isPending}
          onClick={() => (confirm.includes(action) ? setAsking(action) : run(action))}
        >
          <Icon />
          {t(`video.admin.optimization.jobActions.${action}`)}
        </Button>
      ))}
      <Button size="sm" variant="ghost" onClick={onDone}>
        {t('video.admin.optimization.bulk.clear')}
      </Button>
      {running ? <span className="text-xs text-muted-foreground">{t('video.admin.optimization.bulk.busy')}</span> : null}
      <AlertDialog open={asking !== null} onOpenChange={(open) => !open && setAsking(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {asking ? t(`video.admin.optimization.bulk.confirm.${asking}Title`, { count, defaultValue: '' }) : ''}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {asking
                ? t(`video.admin.optimization.bulk.confirm.${asking}Text`, { count, size: size ?? '', defaultValue: '' })
                : ''}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction
              variant={actions.find((a) => a.action === asking)?.destructive ? 'destructive' : 'default'}
              onClick={() => {
                if (asking) run(asking)
                setAsking(null)
              }}
            >
              {asking ? t(`video.admin.optimization.jobActions.${asking}`) : ''}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

/** Zaškrtávátko „vybrat celou stránku“ a nabídka „vybrat vše podle filtru“. */
export function SelectAllHint({
  selection,
  pageIds,
  total,
  onSelectAll,
}: {
  selection: Selection
  pageIds: string[]
  total: number
  onSelectAll: () => void
}) {
  const { t } = useTranslation()
  const pageSelected = !selection.all && pageIds.length > 0 && pageIds.every((id) => selection.ids.has(id))
  if (selection.all) {
    return <p className="text-sm text-muted-foreground">{t('video.admin.optimization.bulk.allSelected', { count: total })}</p>
  }
  if (!pageSelected || total <= pageIds.length) return null
  return (
    <p className="text-sm">
      <span className="text-muted-foreground">{t('video.admin.optimization.bulk.pageSelected', { count: pageIds.length })} </span>
      <button type="button" className="font-medium text-primary underline-offset-4 hover:underline" onClick={onSelectAll}>
        {t('video.admin.optimization.bulk.selectAll', { n: total })}
      </button>
    </p>
  )
}
