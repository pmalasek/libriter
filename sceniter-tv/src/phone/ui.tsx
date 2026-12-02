import type { ComponentType, ReactNode } from 'react'
import { useLayout } from '@/lib/device'
import { ActivityIndicator, Pressable, StyleSheet, Text, View, type StyleProp, type TextProps, type ViewStyle } from 'react-native'
import { Image } from 'expo-image'
import { ChevronDownIcon, type LucideProps } from 'lucide-react-native'
import Svg, { Circle, Defs, RadialGradient, Stop } from 'react-native-svg'
import { fonts, ph, pr, sp } from '@/theme'

/*
 * Základní prvky telefonního rozhraní. Předlohou je mobilní Libriter
 * (libriter-mobile/src/components/ui): stejné velikosti, zaoblení, tokeny
 * palety a chování při stisku (jen průhlednost, žádné zvětšování).
 */

export function Heading({ style, size = 30, ...props }: TextProps & { size?: number }) {
  return (
    <Text
      {...props}
      style={[
        {
          fontFamily: fonts.headingMedium,
          fontSize: size,
          lineHeight: size * 1.15,
          letterSpacing: -0.4,
          color: ph.foreground,
        },
        style,
      ]}
    />
  )
}

/** Název v kartě – font nadpisů v malé velikosti. */
export function Title({ style, size = 14, ...props }: TextProps & { size?: number }) {
  return (
    <Text
      {...props}
      style={[
        {
          fontFamily: fonts.headingMedium,
          fontSize: size,
          lineHeight: size * 1.3,
          color: ph.foreground,
        },
        style,
      ]}
    />
  )
}

export function Body({ style, size = 15, medium = false, ...props }: TextProps & { size?: number; medium?: boolean }) {
  return (
    <Text
      {...props}
      style={[
        {
          fontFamily: medium ? fonts.bodyMedium : fonts.body,
          fontSize: size,
          lineHeight: size * 1.45,
          color: ph.foreground,
        },
        style,
      ]}
    />
  )
}

export function Muted({ style, size = 13, ...props }: TextProps & { size?: number }) {
  return (
    <Text
      {...props}
      style={[
        {
          fontFamily: fonts.body,
          fontSize: size,
          lineHeight: size * 1.45,
          color: ph.mutedForeground,
        },
        style,
      ]}
    />
  )
}

/** Malý štítek nad titulkem v barvě kovu. */
export function Eyebrow({ style, ...props }: TextProps) {
  return (
    <Text
      {...props}
      style={[
        {
          fontFamily: fonts.bodyBold,
          fontSize: 11,
          letterSpacing: 1.2,
          textTransform: 'uppercase',
          color: ph.primary,
        },
        style,
      ]}
    />
  )
}

export function SectionTitle({ style, ...props }: TextProps) {
  return (
    <Text
      {...props}
      style={[
        {
          fontFamily: fonts.headingMedium,
          fontSize: 18,
          lineHeight: 24,
          letterSpacing: -0.2,
          color: ph.foreground,
        },
        style,
      ]}
    />
  )
}

export type ButtonVariant = 'default' | 'outline' | 'ghost' | 'secondary' | 'destructive'
export type ButtonSize = 'sm' | 'md' | 'lg' | 'icon' | 'icon-sm'

const HEIGHT: Record<ButtonSize, number> = {
  sm: 34,
  md: 40,
  lg: 46,
  icon: 40,
  'icon-sm': 32,
}
const FONT: Record<ButtonSize, number> = {
  sm: 13,
  md: 14,
  lg: 15,
  icon: 14,
  'icon-sm': 13,
}

/** Tlačítko jako shadcn `Button` webu a Libriteru – varianty i velikosti se jmenují stejně. */
export function PButton({
  label,
  icon: Icon,
  onPress,
  onPressIn,
  variant = 'default',
  size = 'md',
  disabled = false,
  loading = false,
  style,
  accessibilityLabel,
}: {
  label?: string
  icon?: ComponentType<LucideProps>
  onPress?: () => void
  onPressIn?: () => void
  variant?: ButtonVariant
  size?: ButtonSize
  disabled?: boolean
  loading?: boolean
  style?: StyleProp<ViewStyle>
  accessibilityLabel?: string
}) {
  const iconOnly = size === 'icon' || size === 'icon-sm'
  const background =
    variant === 'default' ? ph.primary : variant === 'secondary' ? ph.secondary : variant === 'destructive' ? ph.destructive : 'transparent'
  const foreground =
    variant === 'default' || variant === 'destructive'
      ? ph.primaryForeground
      : variant === 'secondary'
        ? ph.secondaryForeground
        : ph.foreground
  const iconSize = size === 'lg' ? 18 : size === 'icon-sm' || size === 'sm' ? 15 : 16
  return (
    <Pressable
      onPress={onPress}
      onPressIn={onPressIn}
      disabled={disabled || loading}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? label}
      hitSlop={iconOnly ? 6 : undefined}
      style={({ pressed }) => [
        styles.button,
        {
          height: HEIGHT[size],
          width: iconOnly ? HEIGHT[size] : undefined,
          paddingHorizontal: iconOnly ? 0 : size === 'lg' ? sp.lg : sp.md,
          backgroundColor: background,
          borderColor: variant === 'outline' ? ph.border : 'transparent',
          opacity: disabled ? 0.5 : pressed ? 0.75 : 1,
        },
        style,
      ]}
    >
      {loading ? (
        <ActivityIndicator color={foreground} size="small" />
      ) : (
        <View style={styles.buttonRow}>
          {Icon ? <Icon color={foreground} size={iconSize} strokeWidth={2} /> : null}
          {label && !iconOnly ? (
            <Text
              numberOfLines={1}
              style={{
                color: foreground,
                fontFamily: fonts.bodyMedium,
                fontSize: FONT[size],
                flexShrink: 1,
              }}
            >
              {label}
            </Text>
          ) : null}
        </View>
      )}
    </Pressable>
  )
}

/** Pole výběru (řazení, žánr, řada): vypadá jako select, otevře spodní panel. */
export function SelectField({
  icon: Icon,
  label,
  onPress,
  grow,
}: {
  icon: ComponentType<LucideProps>
  label: string
  onPress: () => void
  grow?: boolean
}) {
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      style={({ pressed }) => [styles.select, grow && { flex: 1 }, pressed && { opacity: 0.75 }]}
    >
      <Icon size={16} color={ph.mutedForeground} />
      <Text numberOfLines={1} style={styles.selectText}>
        {label}
      </Text>
      <ChevronDownIcon size={16} color={ph.mutedForeground} />
    </Pressable>
  )
}

/** Výběrový čip (nastavení, řady seriálu): vybraný má rámeček v barvě kovu. */
export function Chip({
  label,
  selected,
  onPress,
  icon: Icon,
}: {
  label: string
  selected: boolean
  onPress: () => void
  icon?: ComponentType<LucideProps>
}) {
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      accessibilityState={{ selected }}
      style={({ pressed }) => [
        styles.chip,
        {
          borderColor: selected ? ph.primary : ph.border,
          backgroundColor: selected ? ph.primarySoft : 'transparent',
          opacity: pressed ? 0.75 : 1,
        },
      ]}
    >
      {Icon ? <Icon size={15} color={selected ? ph.primary : ph.mutedForeground} strokeWidth={2} /> : null}
      <Text
        style={{
          fontFamily: fonts.bodyMedium,
          fontSize: 14,
          color: selected ? ph.primary : ph.foreground,
        }}
      >
        {label}
      </Text>
    </Pressable>
  )
}

type BadgeVariant = 'secondary' | 'outline' | 'highlight' | 'brand'

/** Štítek jako `Badge` na webu. */
export function Badge({
  label,
  icon: Icon,
  variant = 'secondary',
}: {
  label: string
  icon?: ComponentType<LucideProps>
  variant?: BadgeVariant
}) {
  const background =
    variant === 'secondary' ? ph.secondary : variant === 'highlight' ? ph.highlight : variant === 'brand' ? ph.primary : 'transparent'
  const foreground =
    variant === 'secondary'
      ? ph.secondaryForeground
      : variant === 'highlight'
        ? ph.highlightForeground
        : variant === 'brand'
          ? ph.primaryForeground
          : ph.foreground
  return (
    <View
      style={[
        styles.badge,
        {
          backgroundColor: background,
          borderColor: variant === 'outline' ? ph.border : 'transparent',
        },
      ]}
    >
      {Icon ? <Icon color={foreground} size={12} strokeWidth={2.2} /> : null}
      <Text
        style={{
          color: foreground,
          fontFamily: fonts.bodyMedium,
          fontSize: 12,
        }}
      >
        {label}
      </Text>
    </View>
  )
}

/**
 * Matné sklo: poloprůhledná plocha s hranou, volitelně rozmazaný obrázek
 * titulu pod ní a dvě skvrny záře (brand vlevo, kov vpravo) – hlavičky
 * detailů a hero na Domů.
 */
export function GlassCard({
  children,
  style,
  glow = false,
  backdrop,
  strong = false,
  padded = true,
}: {
  children: ReactNode
  style?: StyleProp<ViewStyle>
  glow?: boolean
  backdrop?: string
  strong?: boolean
  padded?: boolean
}) {
  return (
    <View
      style={[
        styles.glass,
        {
          backgroundColor: strong ? ph.glassStrong : ph.glass,
          padding: padded ? 20 : 0,
        },
        style,
      ]}
    >
      {backdrop ? (
        <Image
          source={backdrop}
          style={[StyleSheet.absoluteFill, { opacity: 0.22 }]}
          contentFit="cover"
          blurRadius={40}
          cachePolicy="memory-disk"
        />
      ) : null}
      {glow ? (
        <>
          <GlowSpot id="g1" color={ph.glow1} opacity={0.55} size={300} style={{ left: -90, top: -110 }} />
          <GlowSpot id="g2" color={ph.glow2} opacity={0.16} size={240} style={{ right: -90, top: -60 }} />
        </>
      ) : null}
      {children}
    </View>
  )
}

/**
 * Skvrna záře: kruh s radiálním přechodem do průhledna. Plný kruh (jako
 * v Libriteru) by měl bez rozostření ostrý okraj. Průhlednost přes
 * stopOpacity – alfu v barvě SVG Android ignoruje.
 */
function GlowSpot({ id, color, opacity, size, style }: { id: string; color: string; opacity: number; size: number; style: ViewStyle }) {
  return (
    <Svg pointerEvents="none" width={size} height={size} style={[styles.spot, style]}>
      <Defs>
        <RadialGradient id={id} cx="50%" cy="50%" r="50%">
          <Stop offset="0" stopColor={color} stopOpacity={opacity} />
          <Stop offset="0.55" stopColor={color} stopOpacity={opacity * 0.45} />
          <Stop offset="1" stopColor={color} stopOpacity={0} />
        </RadialGradient>
      </Defs>
      <Circle cx={size / 2} cy={size / 2} r={size / 2} fill={`url(#${id})`} />
    </Svg>
  )
}

/**
 * Rozložení hero karty: na výšku obrázek nad textem, na šířku vedle sebe –
 * obrázek přes celou šířku by na šířku zabral celý displej.
 */
export function HeroLayout({ image, children }: { image: ReactNode; children: ReactNode }) {
  const { portrait } = useLayout()
  if (portrait) {
    return (
      <>
        {image}
        {children}
      </>
    )
  }
  return (
    <View style={styles.side}>
      <View style={styles.sideImage}>{image}</View>
      <View style={styles.sideText}>{children}</View>
    </View>
  )
}

/** Plná karta pro vedlejší obsah (O filmu, účet). */
export function Card({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[styles.card, style]}>{children}</View>
}

/** Vodorovná řada akcí, zalamuje se. */
export function ActionRow({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[styles.actions, style]}>{children}</View>
}

/** Tenký průběh (karty, kapsle) – 3 body, kov na tlumené dráze. */
export function Progress({ ratio, style }: { ratio: number; style?: StyleProp<ViewStyle> }) {
  if (!(ratio > 0)) return null
  return (
    <View style={[styles.track, style]}>
      <View style={[styles.fill, { width: `${Math.min(100, ratio * 100)}%` }]} />
    </View>
  )
}

const styles = StyleSheet.create({
  select: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: sp.sm,
    height: 40,
    paddingHorizontal: 12,
    borderRadius: pr.lg,
    borderWidth: 1,
    borderColor: ph.border,
    backgroundColor: ph.card,
  },
  selectText: {
    flex: 1,
    fontFamily: fonts.bodyMedium,
    fontSize: 14,
    color: ph.foreground,
  },
  button: {
    borderRadius: pr.lg,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  buttonRow: { flexDirection: 'row', alignItems: 'center', gap: sp.sm },
  chip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    height: 38,
    paddingHorizontal: 14,
    borderRadius: pr.lg,
    borderWidth: 1.5,
  },
  badge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: sp.xs,
    borderRadius: 999,
    borderWidth: 1,
    paddingHorizontal: sp.sm + 2,
    paddingVertical: 3,
  },
  glass: {
    borderRadius: pr['3xl'],
    borderWidth: 1,
    borderColor: ph.glassEdge,
    overflow: 'hidden',
  },
  spot: { position: 'absolute' },
  side: { flexDirection: 'row', alignItems: 'center', gap: sp.lg },
  sideImage: { flex: 0.42 },
  sideText: { flex: 0.58 },
  card: {
    backgroundColor: ph.card,
    borderWidth: 1,
    borderColor: ph.border,
    borderRadius: pr['2xl'],
    padding: sp.md,
  },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: sp.sm },
  track: {
    height: 3,
    borderRadius: 2,
    backgroundColor: 'rgba(255,255,255,0.22)',
    overflow: 'hidden',
  },
  fill: { height: '100%', borderRadius: 2, backgroundColor: ph.primary },
})
