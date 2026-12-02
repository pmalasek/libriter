import { createContext, memo, useContext } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { Image } from 'expo-image'
import { LinearGradient } from 'expo-linear-gradient'
import { UserRoundIcon } from 'lucide-react-native'
import { placeholderGradient, placeholderInitial } from 'sceniter-shared'
import { isTV } from '@/lib/device'
import { Muted, Progress, Title } from '@/phone/ui'
import { card, colors, fonts, ph, pr, px, radius } from '@/theme'

/** Přesah měděného hala kolem zaměřené karty. */
const HALO = px(10)
import { Focusable } from './Focusable'
import { ProgressBar } from './ProgressBar'
import { T } from './T'

interface CardProps {
  title: string
  subtitle?: string
  image?: string
  progress?: number
  onPress: () => void
  onFocus?: () => void
  /** Prst na kartě – telefon tu přednačítá, co TV při zaměření. */
  onPressIn?: () => void
  hasTVPreferredFocus?: boolean
}

/**
 * Náhradní plocha, když titul nemá obrázek: odstín z názvu (stejný jako na
 * webu), velké počáteční písmeno jako vodoznak a název uprostřed.
 */
function Placeholder({ title, wide }: { title: string; wide?: boolean }) {
  const initial = placeholderInitial(title)
  return (
    <View style={[StyleSheet.absoluteFill, styles.placeholder]}>
      <LinearGradient
        colors={placeholderGradient(title)}
        locations={[0, 0.55, 1]}
        start={{ x: 0.1, y: 0 }}
        end={{ x: 0.9, y: 1 }}
        style={StyleSheet.absoluteFill}
      />
      {initial ? (
        <Text style={[styles.placeholderInitial, wide && styles.placeholderInitialWide]} allowFontScaling={false}>
          {initial}
        </Text>
      ) : null}
      {wide ? null : (
        <T variant="section" numberOfLines={4} style={styles.placeholderTitle}>
          {title}
        </T>
      )}
    </View>
  )
}

/**
 * Telefon (jako BookCard v Libriteru): obrázek se zaoblením a jemnou hranou,
 * pod ním název písmem nadpisů a tlumený řádek; stisk jen ztlumí.
 */
/**
 * Šířka buňky mřížky telefonu (Row na výšku): karta se roztáhne na buňku
 * místo své pevné šířky z police.
 */
export const CardWidth = createContext<number | undefined>(undefined)

function PhoneCard({
  title,
  subtitle,
  image,
  progress,
  onPress,
  onPressIn,
  width: fixed,
  ratio,
  wide,
}: CardProps & { width: number; ratio: number; wide?: boolean }) {
  const width = useContext(CardWidth) ?? fixed
  return (
    <Pressable
      onPress={onPress}
      onPressIn={onPressIn}
      accessibilityRole="button"
      accessibilityLabel={title}
      style={({ pressed }) => [{ width }, pressed && { opacity: 0.7 }]}
    >
      <View style={[phone.frame, { width, height: Math.round(width * ratio) }]}>
        {image ? (
          <Image source={image} style={StyleSheet.absoluteFill} contentFit="cover" transition={150} cachePolicy="memory-disk" recyclingKey={image} />
        ) : (
          <Placeholder title={title} wide={wide} />
        )}
        {progress ? <Progress ratio={progress} style={phone.progress} /> : null}
      </View>
      <View style={phone.caption}>
        <Title numberOfLines={wide ? 1 : 2}>{title}</Title>
        {subtitle ? (
          <Muted size={12} numberOfLines={1}>
            {subtitle}
          </Muted>
        ) : null}
      </View>
    </Pressable>
  )
}

/** Plakát 2:3 – mřížky a řady filmů a seriálů. `width` pro mřížku telefonu, která dělí šířku displeje. */
export const PosterCard = memo(function PosterCard({ title, subtitle, image, progress, onPress, onFocus, onPressIn, hasTVPreferredFocus, width = card.posterW }: CardProps & { width?: number }) {
  if (!isTV) return <PhoneCard {...{ title, subtitle, image, progress, onPress, onPressIn, width }} ratio={1.5} />
  const size = width === card.posterW ? undefined : { width, height: Math.round(width * 1.5) }
  return (
    <Focusable onPress={onPress} onFocus={onFocus} onPressIn={onPressIn} hasTVPreferredFocus={hasTVPreferredFocus} style={{ width }}>
      {(focused) => (
        <>
          <View>
            {focused ? <View style={[styles.halo, { borderRadius: radius.card + HALO }]} /> : null}
            <View style={[styles.poster, size, focused && styles.focused]}>
              {image ? (
                <Image source={image} style={StyleSheet.absoluteFill} contentFit="cover" transition={180} cachePolicy="memory-disk" recyclingKey={image} />
              ) : (
                <Placeholder title={title} />
              )}
              {progress ? <ProgressBar ratio={progress} style={styles.cardProgress} light /> : null}
            </View>
          </View>
          <View style={styles.caption}>
            <T variant="caption" numberOfLines={1} dim={!focused}>
              {title}
            </T>
            {subtitle ? (
              <T variant="small" faint numberOfLines={1}>
                {subtitle}
              </T>
            ) : null}
          </View>
        </>
      )}
    </Focusable>
  )
})

/** Široká karta 16:9 – pokračovat ve sledování, díly seriálu. `width` jen pro mřížku dílů. */
export const WideCard = memo(function WideCard({ title, subtitle, image, progress, onPress, onFocus, onPressIn, hasTVPreferredFocus, width = card.wideW }: CardProps & { width?: number }) {
  if (!isTV) return <PhoneCard {...{ title, subtitle, image, progress, onPress, onPressIn, width }} ratio={9 / 16} wide />
  const size = width === card.wideW ? undefined : { width, height: Math.round((width * 9) / 16) }
  return (
    <Focusable onPress={onPress} onFocus={onFocus} onPressIn={onPressIn} hasTVPreferredFocus={hasTVPreferredFocus} style={{ width }}>
      {(focused) => (
        <View>
          {focused ? <View style={[styles.halo, { borderRadius: radius.card + HALO }]} /> : null}
          <View style={[styles.wide, size, focused && styles.focused]}>
            {image ? (
              <Image source={image} style={StyleSheet.absoluteFill} contentFit="cover" transition={180} cachePolicy="memory-disk" recyclingKey={image} />
            ) : (
              <Placeholder title={title} wide />
            )}
            <LinearGradient colors={['transparent', 'rgba(0,0,0,0.85)']} style={styles.wideShade} />
            <View style={styles.wideText}>
              <T variant="bodyMedium" numberOfLines={1}>
                {title}
              </T>
              {subtitle ? (
                <T variant="small" dim numberOfLines={1}>
                  {subtitle}
                </T>
              ) : null}
              {progress ? <ProgressBar ratio={progress} style={{ marginTop: px(10) }} light /> : null}
            </View>
          </View>
        </View>
      )}
    </Focusable>
  )
})

/** Šířka karty osoby – řady obsazení (zaskakování). */
export const PERSON_W = isTV ? px(200) : 84

/** Kulatá fotka osoby – obsazení v detailu. */
export const PersonCard = memo(function PersonCard(props: CardProps) {
  return isTV ? <PersonCardTV {...props} /> : <PersonCardPhone {...props} />
})

function PersonCardPhone({ title, subtitle, image, onPress }: CardProps) {
  const width = useContext(CardWidth) ?? PERSON_W
  return (
      <Pressable onPress={onPress} accessibilityRole="button" accessibilityLabel={title} style={({ pressed }) => [phone.person, { width }, pressed && { opacity: 0.7 }]}>
        <View style={[phone.avatar, { width: Math.min(AVATAR, width - 4), height: Math.min(AVATAR, width - 4) }]}>
          {image ? (
            <Image source={image} style={StyleSheet.absoluteFill} contentFit="cover" transition={150} cachePolicy="memory-disk" />
          ) : (
            <UserRoundIcon size={30} color={ph.mutedForeground} strokeWidth={1.5} />
          )}
        </View>
        <Title size={13} numberOfLines={1} style={{ marginTop: 8, textAlign: 'center' }}>
          {title}
        </Title>
        {subtitle ? (
          <Muted size={11} numberOfLines={1} style={{ textAlign: 'center' }}>
            {subtitle}
          </Muted>
        ) : null}
      </Pressable>
  )
}

function PersonCardTV({ title, subtitle, image, onPress }: CardProps) {
  const size = px(170)
  return (
    <Focusable onPress={onPress} style={{ width: px(200), alignItems: 'center' }}>
      {(focused) => (
        <>
          <View>
            {focused ? <View style={[styles.halo, { borderRadius: size / 2 + HALO }]} /> : null}
            <View style={[{ width: size, height: size, borderRadius: size / 2 }, styles.person, focused && styles.focused]}>
            {image ? (
              <Image source={image} style={StyleSheet.absoluteFill} contentFit="cover" transition={180} cachePolicy="memory-disk" />
            ) : (
              <T variant="title" faint>
                {title.slice(0, 1)}
              </T>
            )}
            </View>
          </View>
          <T variant="caption" numberOfLines={1} dim={!focused} style={{ marginTop: px(14), textAlign: 'center' }}>
            {title}
          </T>
          {subtitle ? (
            <T variant="small" faint numberOfLines={1} style={{ textAlign: 'center' }}>
              {subtitle}
            </T>
          ) : null}
        </>
      )}
    </Focusable>
  )
}

const styles = StyleSheet.create({
  poster: {
    width: card.posterW,
    height: card.posterH,
    borderRadius: radius.card,
    overflow: 'hidden',
    backgroundColor: colors.surface,
    borderWidth: px(4),
    borderColor: colors.edge,
  },
  wide: {
    width: card.wideW,
    height: card.wideH,
    borderRadius: radius.card,
    overflow: 'hidden',
    backgroundColor: colors.surface,
    borderWidth: px(4),
    borderColor: colors.edge,
  },
  person: {
    overflow: 'hidden',
    backgroundColor: colors.surfaceHi,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: px(4),
    borderColor: colors.edge,
  },
  // Měkké halo v akcentu pod bílým rámečkem – Android stínům barvu nedá.
  halo: { position: 'absolute', top: -HALO, left: -HALO, right: -HALO, bottom: -HALO, backgroundColor: colors.accentSoft },
  focused: {
    borderColor: colors.focus,
    shadowColor: '#000',
    shadowOpacity: 0.6,
    shadowRadius: px(24),
    shadowOffset: { width: 0, height: px(12) },
    elevation: 12,
  },
  placeholder: { alignItems: 'center', justifyContent: 'center', padding: px(24), overflow: 'hidden' },
  // Vodoznak: Text bez lineHeight a s includeFontPadding=false – Android
  // jinak glyf ořízne podle řádku a z písmene zbudou kusy.
  placeholderInitial: {
    position: 'absolute',
    right: -px(10),
    bottom: -px(24),
    fontFamily: fonts.heading,
    fontSize: px(240),
    includeFontPadding: false,
    color: 'rgba(255,255,255,0.1)',
  },
  placeholderInitialWide: { right: px(16), bottom: -px(44), fontSize: px(210) },
  placeholderTitle: { textAlign: 'center', color: '#FFFFFF' },
  caption: { marginTop: px(14), gap: px(2) },
  cardProgress: { position: 'absolute', left: px(14), right: px(14), bottom: px(14) },
  wideShade: { position: 'absolute', left: 0, right: 0, bottom: 0, height: '65%' },
  wideText: { position: 'absolute', left: px(22), right: px(22), bottom: px(18) },
})

const AVATAR = 72

const phone = StyleSheet.create({
  frame: {
    borderRadius: pr.lg,
    overflow: 'hidden',
    backgroundColor: ph.muted,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: ph.glassEdge,
  },
  progress: { position: 'absolute', left: 8, right: 8, bottom: 8 },
  caption: { marginTop: 8, gap: 2 },
  person: { alignItems: 'center' },
  avatar: {
    width: AVATAR,
    height: AVATAR,
    borderRadius: AVATAR / 2,
    overflow: 'hidden',
    backgroundColor: ph.muted,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 2,
    borderColor: ph.background,
  },
})
