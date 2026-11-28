import { useEffect, useRef, useState } from 'react'
import { AccessibilityInfo, Animated, Easing, StyleSheet, View } from 'react-native'
import Svg, { Circle, Defs, G, Mask, Path, RadialGradient, Rect, Stop } from 'react-native-svg'
import { BACKDROP_LINES, BACKDROP_LINES_VIEWBOX } from 'sceniter-shared'
import { colors, px } from '@/theme'

/** Posun kresby tam a zpět – stejně pomalý jako na webu (60 s jedním směrem). */
const DRIFT_MS = 60_000

/**
 * Záře v pozadí sekcí bez vlastního backdropu (hledání, nastavení) a nad
 * backdropem knihovny: petrolejová skvrna vlevo nahoře, měděná vpravo dole –
 * stejný motiv jako aurora na webu. Skvrny stojí (výkon televizí).
 *
 * Nad nimi je kresba vlnitých linek se stejnou geometrií jako na webu
 * (core-shared). Pomalu se posouvá: Animated s nativním driverem hýbe jen
 * hotovou vrstvou, SVG se nepřekresluje. Vrstva je o kus větší než plocha,
 * aby posun neodhalil okraj. Při omezení animací v systému kresba stojí.
 */
export function Glow() {
  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="none">
      <Svg width="100%" height="100%" viewBox="0 0 100 100" preserveAspectRatio="none">
        <Defs>
          {/* Průhlednost jen přes stopOpacity – alfu v barvě SVG na Androidu ignoruje. */}
          <RadialGradient id="cool" cx="50%" cy="50%" r="50%">
            <Stop offset="0" stopColor={colors.glowCool} stopOpacity={0.45} />
            <Stop offset="0.6" stopColor={colors.glowCool} stopOpacity={0.14} />
            <Stop offset="1" stopColor={colors.glowCool} stopOpacity={0} />
          </RadialGradient>
          <RadialGradient id="warm" cx="50%" cy="50%" r="50%">
            <Stop offset="0" stopColor={colors.glowWarm} stopOpacity={0.22} />
            <Stop offset="0.6" stopColor={colors.glowWarm} stopOpacity={0.07} />
            <Stop offset="1" stopColor={colors.glowWarm} stopOpacity={0} />
          </RadialGradient>
        </Defs>
        <Circle cx="12" cy="8" r="55" fill="url(#cool)" />
        <Circle cx="96" cy="100" r="48" fill="url(#warm)" />
      </Svg>
      <DriftingLines />
    </View>
  )
}

function DriftingLines() {
  const progress = useRef(new Animated.Value(0)).current
  const [reduceMotion, setReduceMotion] = useState(false)

  useEffect(() => {
    let alive = true
    AccessibilityInfo.isReduceMotionEnabled().then((v) => alive && setReduceMotion(v))
    const sub = AccessibilityInfo.addEventListener('reduceMotionChanged', setReduceMotion)
    return () => {
      alive = false
      sub.remove()
    }
  }, [])

  useEffect(() => {
    if (reduceMotion) {
      progress.setValue(0)
      return
    }
    const ease = Easing.inOut(Easing.sin)
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(progress, { toValue: 1, duration: DRIFT_MS, easing: ease, useNativeDriver: true }),
        Animated.timing(progress, { toValue: 0, duration: DRIFT_MS, easing: ease, useNativeDriver: true }),
      ]),
    )
    loop.start()
    return () => loop.stop()
  }, [reduceMotion, progress])

  const translateX = progress.interpolate({ inputRange: [0, 1], outputRange: [0, -px(58)] })
  const translateY = progress.interpolate({ inputRange: [0, 1], outputRange: [0, px(31)] })

  return (
    <Animated.View
      style={[styles.lines, { transform: [{ translateX }, { translateY }] }]}
      renderToHardwareTextureAndroid
      shouldRasterizeIOS
    >
      <Svg width="100%" height="100%" viewBox={BACKDROP_LINES_VIEWBOX} preserveAspectRatio="xMidYMid slice">
        <Defs>
          {/* Linky jsou nejvýraznější mírně vpravo nad středem a ke krajům mizí (jako na webu). */}
          <RadialGradient id="linesFade" cx="62%" cy="42%" r="85%">
            <Stop offset="0.35" stopColor="#FFFFFF" stopOpacity={1} />
            <Stop offset="1" stopColor="#FFFFFF" stopOpacity={0} />
          </RadialGradient>
          <Mask id="linesMask" x="0" y="0" width="1600" height="1000" maskUnits="userSpaceOnUse">
            <Rect x="0" y="0" width="1600" height="1000" fill="url(#linesFade)" />
          </Mask>
        </Defs>
        <G mask="url(#linesMask)" fill="none" strokeLinecap="round">
          {BACKDROP_LINES.map((line, i) => (
            <Path
              key={i}
              d={line.d}
              stroke={line.warm ? colors.linesWarm : colors.linesCool}
              strokeOpacity={line.warm ? 0.36 : 0.2}
              strokeWidth={line.warm ? 1.3 : 1}
            />
          ))}
        </G>
      </Svg>
    </Animated.View>
  )
}

const styles = StyleSheet.create({
  /* O kus větší než plocha – posun o px(58) × px(31) nikdy neodhalí okraj. */
  lines: {
    position: 'absolute',
    top: -px(64),
    left: -px(64),
    right: -px(64),
    bottom: -px(64),
  },
})
