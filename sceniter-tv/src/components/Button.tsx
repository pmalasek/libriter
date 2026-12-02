import { forwardRef } from 'react'
import { StyleSheet, View } from 'react-native'
import type { LucideIcon } from 'lucide-react-native'
import { colors, px, radius } from '@/theme'
import { isTV } from '@/lib/device'
import type { TVView } from '@/lib/tv'
import { Chip, PButton } from '@/phone/ui'
import { Focusable, type FocusableProps } from './Focusable'
import { T } from './T'

interface Props extends Omit<FocusableProps, 'children'> {
  label?: string
  icon?: LucideIcon
  /** Hlavní akce obrazovky – v klidu v barvě značky. */
  primary?: boolean
  /** Vybraná položka (přepínače v nastavení, výběr stopy). */
  selected?: boolean
}

/** Tlačítko ve stylu Apple TV: v klidu poloprůhledné, zaměřené bílé. */
export const Button = forwardRef<TVView, Props>(function Button({ label, icon: Icon, primary, selected, style, ...rest }, ref) {
  // Telefon: tlačítka a čipy Libriteru. Volba s `selected` (nastavení, stopy) je čip.
  if (!isTV) {
    const press = () => rest.onPress?.(undefined as never)
    if (selected !== undefined && label) return <Chip label={label} icon={Icon} selected={selected} onPress={press} />
    return (
      <PButton
        label={label}
        icon={Icon}
        variant={primary ? 'default' : 'outline'}
        size={label ? 'lg' : 'icon'}
        disabled={rest.disabled ?? undefined}
        onPress={press}
        onPressIn={rest.onPressIn ? () => rest.onPressIn?.(undefined as never) : undefined}
        accessibilityLabel={rest.accessibilityLabel}
        // Hlavní akce v řadě (detail) zabere zbylou šířku – na dosah palce.
        style={[primary && styles.grow, style]}
      />
    )
  }
  return (
    <Focusable ref={ref} scale={1.06} {...rest}>
      {(focused) => {
        const fg = focused ? colors.onFocus : colors.text
        return (
          <View
            style={[
              styles.base,
              !label && styles.iconOnly,
              { backgroundColor: focused ? colors.focus : primary ? colors.accentDeep : 'rgba(255,255,255,0.12)' },
              style,
            ]}
          >
            {Icon ? <Icon size={px(34)} color={fg} strokeWidth={2.2} /> : null}
            {label ? (
              <T variant="bodyMedium" style={{ color: fg }}>
                {label}
              </T>
            ) : null}
            {selected ? <View style={[styles.dot, { backgroundColor: focused ? colors.accentDeep : colors.accent }]} /> : null}
          </View>
        )
      }}
    </Focusable>
  )
})

/** Výška tlačítka: na telefonu aspoň 44 pt – doporučená plocha pro prst. */
const HEIGHT = isTV ? px(76) : Math.max(px(76), 44)

const styles = StyleSheet.create({
  base: {
    flexDirection: 'row',
    alignItems: 'center',
    // Na telefonu se tlačítko smí roztáhnout (Přehrát přes celou šířku) – obsah
    // zůstane uprostřed. Na TV beze změny: mřížka žánrů má popisky vlevo.
    justifyContent: isTV ? 'flex-start' : 'center',
    gap: px(14),
    height: HEIGHT,
    paddingHorizontal: px(36),
    borderRadius: radius.button,
  },
  iconOnly: { width: HEIGHT, paddingHorizontal: 0, justifyContent: 'center' },
  grow: { flexGrow: 1 },
  dot: { width: px(12), height: px(12), borderRadius: px(6), marginLeft: px(6) },
})
