import { Slider as SliderPrimitive } from 'radix-ui'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { formatClock } from 'sceniter-shared'
import { cn } from 'core-web/src/lib/utils'

/**
 * Posuvník přehrávače: časy nad ním, dotyková plocha 44 px. Během tažení se
 * mění jen zobrazení, skočí se až po puštění. Světlejší pruh ukazuje část,
 * na kterou jde skočit (u rostoucího playlistu přebalení roste).
 */
export function PlayerSeekBar({
  position,
  duration,
  available,
  readyFrom = 0,
  onSeek,
  onScrubChange,
}: {
  position: number
  duration: number
  available: number
  /** Začátek už hotové části videa (nenulový při přebalení od místa skoku). */
  readyFrom?: number
  onSeek: (sec: number) => void
  onScrubChange: (active: boolean) => void
}) {
  const { t } = useTranslation()
  const [scrub, setScrub] = useState<number | null>(null)
  const length = Math.max(duration, 1)
  const shown = Math.min(scrub ?? position, length)
  const readyEndPct = duration > 0 ? Math.min(100, (available / duration) * 100) : 0
  const readyStartPct = duration > 0 ? Math.min(readyEndPct, (readyFrom / duration) * 100) : 0

  return (
    <div>
      <div className="flex items-center justify-between text-sm text-white/90 tabular-nums">
        <span>{formatClock(shown)}</span>
        <span className="text-white/70">{formatClock(duration)}</span>
      </div>
      <SliderPrimitive.Root
        value={[shown]}
        max={length}
        step={1}
        disabled={duration <= 0}
        onValueChange={([value]) => {
          if (scrub === null) onScrubChange(true)
          setScrub(value)
        }}
        onValueCommit={([value]) => {
          onSeek(value)
          setScrub(null)
          onScrubChange(false)
        }}
        aria-label={t('video.player.position')}
        className="group relative flex h-11 w-full cursor-pointer touch-none items-center select-none data-disabled:opacity-50"
      >
        <SliderPrimitive.Track className="relative h-1.5 grow overflow-hidden rounded-full bg-white/25 transition-[height] group-hover:h-2">
          <div
            className="absolute inset-y-0 bg-white/35"
            style={{ left: `${readyStartPct}%`, width: `${readyEndPct - readyStartPct}%` }}
          />
          <SliderPrimitive.Range className="bg-brand-gradient absolute h-full" />
        </SliderPrimitive.Track>
        <SliderPrimitive.Thumb
          className={cn(
            'block size-5 rounded-full bg-white shadow-md transition-transform focus-visible:ring-4 focus-visible:ring-white/50 focus-visible:outline-hidden',
            scrub !== null && 'scale-125',
          )}
        />
      </SliderPrimitive.Root>
    </div>
  )
}

/** Hlasitost 0–1, bílá na tmavém pozadí přehrávače (jen pro myš). */
export function PlayerVolume({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  const { t } = useTranslation()
  return (
    <SliderPrimitive.Root
      value={[value]}
      max={1}
      step={0.05}
      onValueChange={([v]) => onChange(v)}
      aria-label={t('video.player.volume')}
      className="relative flex h-11 w-24 cursor-pointer touch-none items-center select-none"
    >
      <SliderPrimitive.Track className="relative h-1 grow overflow-hidden rounded-full bg-white/25">
        <SliderPrimitive.Range className="absolute h-full bg-white" />
      </SliderPrimitive.Track>
      <SliderPrimitive.Thumb className="block size-3.5 rounded-full bg-white shadow focus-visible:ring-4 focus-visible:ring-white/50 focus-visible:outline-hidden" />
    </SliderPrimitive.Root>
  )
}
