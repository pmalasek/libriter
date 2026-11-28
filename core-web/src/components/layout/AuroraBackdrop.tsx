import { BACKDROP_LINES, BACKDROP_LINES_VIEWBOX } from 'core-shared'
import { cn } from '../../lib/utils'

/* Linky jsou nejvýraznější mírně vpravo nad středem a ke krajům mizí. */
const LINES_MASK = 'radial-gradient(ellipse 85% 85% at 62% 42%, #000 35%, transparent 100%)'

/**
 * Klidná záře v odstínu zvoleného barevného schématu. Leží pod sklem všude
 * tam, kde není co rozmazávat – tedy když nic nehraje a na přihlašovacích
 * stránkách, kde přehrávač vůbec není.
 *
 * Skvrny jsou radiální gradienty, ne rozostřené tvary: `filter: blur` by se
 * na animovaném prvku přes celou obrazovku počítal v každém snímku znovu.
 *
 * Nad skvrnami je jemná kresba vlnitých linek (geometrie v core-shared,
 * stejná jako na televizi). Maska stojí, posouvá se jen vnitřní vrstva –
 * o kus větší než plocha, aby posun neodhalil okraj. Při vyšším kontrastu
 * kresba zmizí.
 */
export function AuroraBackdrop({ className }: { className?: string }) {
  return (
    <div
      aria-hidden
      className={cn('pointer-events-none absolute inset-0 overflow-hidden', className)}
    >
      <div className="animate-aurora absolute -top-1/4 -left-1/4 size-[70vmax] rounded-full bg-[radial-gradient(closest-side,var(--aurora-1),transparent)] will-change-transform" />
      <div className="animate-aurora absolute top-1/3 -right-1/4 size-[60vmax] rounded-full bg-[radial-gradient(closest-side,var(--aurora-2),transparent)] will-change-transform [animation-delay:-16s] [animation-duration:64s]" />
      <div className="animate-aurora absolute -bottom-1/3 left-1/3 size-[65vmax] rounded-full bg-[radial-gradient(closest-side,var(--aurora-3),transparent)] will-change-transform [animation-delay:-32s] [animation-duration:56s]" />

      <div
        className="absolute inset-0 contrast-more:hidden"
        style={{ maskImage: LINES_MASK, WebkitMaskImage: LINES_MASK }}
      >
        <div className="animate-lines absolute -inset-16 will-change-transform">
          <svg
            className="size-full"
            viewBox={BACKDROP_LINES_VIEWBOX}
            preserveAspectRatio="xMidYMid slice"
            fill="none"
            strokeLinecap="round"
          >
            {BACKDROP_LINES.map((line, i) => (
              <path
                key={i}
                d={line.d}
                stroke={line.warm ? 'var(--lines-warm)' : 'var(--lines-cool)'}
                strokeWidth={line.warm ? 1.3 : 1}
              />
            ))}
          </svg>
        </div>
      </div>
    </div>
  )
}
