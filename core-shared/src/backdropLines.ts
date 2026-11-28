/**
 * Kresba v pozadí: svazek jemných vlnitých linek jako vrstevnice. Jedna
 * geometrie pro web (core-web AuroraBackdrop) i televizi (sceniter-tv Glow),
 * ať obě aplikace vypadají stejně.
 *
 * Souřadnice jsou v ploše BACKDROP_LINES_VIEWBOX (1600 × 1000), vykreslují se
 * s preserveAspectRatio "xMidYMid slice". Linky přesahují plochu vodorovně,
 * aby pomalý posun na webu neodhalil jejich konce.
 *
 * Fáze každé vlny se s pořadím linky mírně posouvá, takže se linky sbíhají
 * a rozbíhají jako vrstevnice. Posun mezi sousedními linkami je menší než
 * jejich rozestup, proto se nikdy nekříží.
 */

export const BACKDROP_LINES_VIEWBOX = '0 0 1600 1000'

export interface BackdropLine {
  d: string
  /** Kovová linka (měď, zlato) – každá šestá; ostatní jsou v barvě tématu. */
  warm: boolean
}

const LINE_COUNT = 26
const GAP = 36
const STEP = 46

const r = (n: number) => Math.round(n * 10) / 10

/** Hladká křivka bodů (Catmull-Rom převedený na kubické Bézierovy segmenty). */
function smoothPath(points: [number, number][]): string {
  let d = `M${r(points[0][0])} ${r(points[0][1])}`
  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i - 1] ?? points[i]
    const p1 = points[i]
    const p2 = points[i + 1]
    const p3 = points[i + 2] ?? p2
    d +=
      `C${r(p1[0] + (p2[0] - p0[0]) / 6)} ${r(p1[1] + (p2[1] - p0[1]) / 6)} ` +
      `${r(p2[0] - (p3[0] - p1[0]) / 6)} ${r(p2[1] - (p3[1] - p1[1]) / 6)} ` +
      `${r(p2[0])} ${r(p2[1])}`
  }
  return d
}

function buildLines(): BackdropLine[] {
  const lines: BackdropLine[] = []
  for (let i = 0; i < LINE_COUNT; i++) {
    const points: [number, number][] = []
    for (let x = -120; x <= 1720; x += STEP) {
      const y =
        80 +
        i * GAP +
        70 * Math.sin(x * 0.0032 + i * 0.11) +
        40 * Math.sin(x * 0.0071 - i * 0.23 + 1.3) +
        25 * Math.sin(x * 0.013 + i * 0.4)
      points.push([x, y])
    }
    lines.push({ d: smoothPath(points), warm: i % 6 === 3 })
  }
  return lines
}

export const BACKDROP_LINES: readonly BackdropLine[] = buildLines()
