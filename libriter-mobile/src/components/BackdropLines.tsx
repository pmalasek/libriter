import { useEffect, useRef, useState } from 'react'
import { AccessibilityInfo, Animated, Easing, StyleSheet, View } from 'react-native'
import Svg, { Defs, G, Mask, Path, RadialGradient, Rect, Stop } from 'react-native-svg'
import { useIsFocused } from 'expo-router'
import { BACKDROP_LINES, BACKDROP_LINES_VIEWBOX } from 'libriter-shared'

import { useTheme } from '@/theme'

/** Posun kresby tam a zpět – stejně pomalý jako na webu a televizi (60 s jedním směrem). */
const DRIFT_MS = 60_000
const DRIFT_X = 40
const DRIFT_Y = 22
/** O kolik je vrstva větší než plocha, aby posun neodhalil okraj. */
const BLEED = 48

/**
 * Kresba vlnitých linek v pozadí obrazovky – stejná geometrie (core-shared)
 * i barvy jako `--lines-cool` / `--lines-warm` na webu: ve světlém režimu sytá
 * brand barva a tmavší kov, v tmavém světlý highlight a kov.
 *
 * Pomalu se posouvá: Animated s nativním driverem hýbe jen hotovou vrstvou,
 * SVG se nepřekresluje. Stojí na obrazovkách, které nejsou vidět (taby zůstávají
 * připojené), a při omezení animací v systému.
 * Leží pod obsahem, ovládání ani rozložení neovlivňuje.
 */
export function BackdropLines() {
  const { colors, resolved } = useTheme()
  const dark = resolved === 'dark'
  const cool = dark ? colors.highlight : colors.brand
  const warm = dark ? colors.metal : colors.primary

  const progress = useRef(new Animated.Value(0)).current
  const [reduceMotion, setReduceMotion] = useState(false)
  const focused = useIsFocused()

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
    if (!focused) return
    const ease = Easing.inOut(Easing.sin)
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(progress, { toValue: 1, duration: DRIFT_MS, easing: ease, useNativeDriver: true }),
        Animated.timing(progress, { toValue: 0, duration: DRIFT_MS, easing: ease, useNativeDriver: true }),
      ]),
    )
    loop.start()
    return () => loop.stop()
  }, [reduceMotion, focused, progress])

  const translateX = progress.interpolate({ inputRange: [0, 1], outputRange: [0, -DRIFT_X] })
  const translateY = progress.interpolate({ inputRange: [0, 1], outputRange: [0, DRIFT_Y] })

  return (
    <View style={styles.clip} pointerEvents="none">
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
          {/* Průhlednost jen přes strokeOpacity – alfu v barvě SVG Android ignoruje. */}
          <G mask="url(#linesMask)" fill="none" strokeLinecap="round">
            {BACKDROP_LINES.map((line, i) => (
              <Path
                key={i}
                d={line.d}
                stroke={line.warm ? warm : cool}
                strokeOpacity={line.warm ? (dark ? 0.36 : 0.42) : dark ? 0.2 : 0.24}
                strokeWidth={line.warm ? 1.3 : 1}
              />
            ))}
          </G>
        </Svg>
      </Animated.View>
    </View>
  )
}

const styles = StyleSheet.create({
  clip: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, overflow: 'hidden' },
  lines: { position: 'absolute', top: -BLEED, left: -BLEED, right: -BLEED, bottom: -BLEED },
})
