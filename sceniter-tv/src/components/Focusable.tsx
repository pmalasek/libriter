import { forwardRef, useRef, useState, type ReactNode } from 'react'
import { Animated, Pressable, type PressableProps, type StyleProp, type ViewStyle } from 'react-native'
import { card } from '@/theme'
import { isTV } from '@/lib/device'
import { hostRef, type TVView } from '@/lib/tv'

export interface FocusableProps extends Omit<PressableProps, 'children' | 'style'> {
  style?: StyleProp<ViewStyle>
  /** Zvětšení při zaměření; false = bez animace (tlačítka v řadě, seznamy). */
  scale?: number | false
  children: ReactNode | ((focused: boolean) => ReactNode)
}

/** Zmenšení pod prstem – dotyk nemá fokus, odezvu dává stisk. */
const PRESS_SCALE = 0.96

/**
 * Základ všeho, na co jde ovladačem najet nebo ťuknout.
 *
 * Televize: plynulé zvětšení při zaměření (nativní animace, nezatěžuje JS)
 * a stav focused pro vzhled potomků. Telefon: fokus nemá, potomci dostávají
 * focused = false a prvek se pod prstem lehce zmenší a ztlumí.
 */
export const Focusable = forwardRef<TVView, FocusableProps>(function Focusable(
  { style, scale = card.focusScale, children, onFocus, onBlur, onPressIn, onPressOut, hasTVPreferredFocus, ...rest },
  ref,
) {
  const [focused, setFocused] = useState(false)
  // Na tvOS si prvek s hasTVPreferredFocus bere fokus zpět při každé změně
  // rozložení (RCTViewComponentView updateLayoutMetrics) – po otevření menu
  // by ho karta hned sebrala. Žádost proto platí jen do prvního zaměření;
  // když zmizí a přijde znovu, platí zase.
  const [granted, setGranted] = useState(false)
  if (!hasTVPreferredFocus && granted) setGranted(false)
  const anim = useRef(new Animated.Value(1)).current
  const dim = useRef(new Animated.Value(1)).current

  const animate = (to: number) => {
    if (scale === false) return
    Animated.spring(anim, { toValue: to, useNativeDriver: true, friction: 7, tension: 90 }).start()
  }

  const press = (down: boolean) => {
    Animated.parallel([
      Animated.spring(anim, { toValue: down ? PRESS_SCALE : 1, useNativeDriver: true, friction: 8, tension: 300 }),
      Animated.timing(dim, { toValue: down ? 0.8 : 1, duration: down ? 60 : 160, useNativeDriver: true }),
    ]).start()
  }

  if (!isTV) {
    return (
      <Pressable
        ref={hostRef(ref)}
        {...rest}
        onPressIn={(e) => {
          press(true)
          onPressIn?.(e)
        }}
        onPressOut={(e) => {
          press(false)
          onPressOut?.(e)
        }}
      >
        <Animated.View style={[style, { opacity: dim, transform: [{ scale: anim }] }]}>
          {typeof children === 'function' ? children(false) : children}
        </Animated.View>
      </Pressable>
    )
  }

  return (
    <Pressable
      ref={hostRef(ref)}
      {...rest}
      hasTVPreferredFocus={!!hasTVPreferredFocus && !granted}
      onPressIn={onPressIn}
      onPressOut={onPressOut}
      onFocus={(e) => {
        if (hasTVPreferredFocus) setGranted(true)
        setFocused(true)
        animate(scale || 1)
        onFocus?.(e)
      }}
      onBlur={(e) => {
        setFocused(false)
        animate(1)
        onBlur?.(e)
      }}
    >
      <Animated.View style={[style, scale === false ? null : { transform: [{ scale: anim }] }]}>
        {typeof children === 'function' ? children(focused) : children}
      </Animated.View>
    </Pressable>
  )
})
