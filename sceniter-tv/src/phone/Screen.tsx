import type { ReactNode } from 'react'
import { Pressable, RefreshControl, ScrollView, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native'
import { router } from 'expo-router'
import { useTranslation } from 'react-i18next'
import { ArrowLeftIcon, ChevronDownIcon, ChevronRightIcon } from 'lucide-react-native'
import { Glow } from '@/components/Glow'
import { useLayout } from '@/lib/device'
import { fonts, ph, pr, sp, TAB_BAR_HEIGHT } from '@/theme'
import { Body, Eyebrow, Heading, Muted, SectionTitle } from './ui'

/** Místo dole: lišta tabů a kus vzduchu, nebo jen home indikátor (detaily). */
export function useBottomSpace(tabs: boolean): number {
  const { insets } = useLayout()
  return tabs ? TAB_BAR_HEIGHT + insets.bottom + sp.lg : insets.bottom + sp.xl
}

/**
 * Rolovací plátno telefonu jako `Screen` v Libriteru: pozadí s vlnitými
 * linkami, bezpečnou zónu nahoře drží rám (obsah tak nikdy nejede pod hodiny),
 * okraje 16 a místo dole pro lištu tabů.
 */
export function Screen({
  children,
  tabs = false,
  refreshing,
  onRefresh,
  contentStyle,
  background = !tabs,
}: {
  children: ReactNode
  /** Obrazovka v hlavních sekcích – dole je lišta tabů. */
  tabs?: boolean
  refreshing?: boolean
  onRefresh?: () => void
  contentStyle?: StyleProp<ViewStyle>
  /** Pozadí s linkami – hlavní sekce (tabs) ho mají společné v layoutu. */
  background?: boolean
}) {
  const { insets } = useLayout()
  const bottom = useBottomSpace(tabs)
  return (
    <View style={[styles.frame, { paddingTop: insets.top }]}>
      {background ? <Glow /> : null}
      <ScrollView
        style={styles.scroll}
        contentInsetAdjustmentBehavior="never"
        automaticallyAdjustContentInsets={false}
        keyboardShouldPersistTaps="handled"
        showsVerticalScrollIndicator={false}
        contentContainerStyle={[
          styles.content,
          { paddingTop: sp.md, paddingBottom: bottom, paddingLeft: sp.md + insets.left, paddingRight: sp.md + insets.right },
          contentStyle,
        ]}
        refreshControl={
          onRefresh ? (
            <RefreshControl refreshing={Boolean(refreshing)} onRefresh={onRefresh} tintColor={ph.primary} colors={[ph.primary]} progressBackgroundColor={ph.card} />
          ) : undefined
        }
      >
        {children}
      </ScrollView>
    </View>
  )
}

/** „← Zpět“ – tichý odkaz nad detailem (iPhone nemá systémové Zpět). */
export function BackLink({ label }: { label?: string }) {
  const { t } = useTranslation()
  return (
    <Pressable
      onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))}
      style={({ pressed }) => [styles.back, pressed && { opacity: 0.6 }]}
      hitSlop={10}
      accessibilityRole="button"
    >
      <ArrowLeftIcon color={ph.foreground} size={18} />
      <Body size={14} medium>
        {label ?? t('common.back')}
      </Body>
    </Pressable>
  )
}

/** Hlavička stránky: štítek, titulek, popis a pod nimi ovládání. `panel` = skleněný blok. */
export function PageHeader({
  eyebrow,
  title,
  description,
  panel = false,
  onTitlePress,
  children,
}: {
  eyebrow?: string
  title: string
  /** Titulek je přepínač (název knihovny) – šipka dolů a ťuknutí. */
  onTitlePress?: () => void
  description?: string
  panel?: boolean
  children?: ReactNode
}) {
  return (
    <View style={[styles.header, panel && styles.panel]}>
      {eyebrow ? <Eyebrow style={{ marginBottom: 6 }}>{eyebrow}</Eyebrow> : null}
      {onTitlePress ? (
        <Pressable onPress={onTitlePress} accessibilityRole="button" style={({ pressed }) => [styles.titleRow, pressed && { opacity: 0.7 }]}>
          <Heading numberOfLines={1} style={{ flexShrink: 1 }}>
            {title}
          </Heading>
          <ChevronDownIcon size={24} color={ph.primary} strokeWidth={2.2} style={{ marginTop: 4 }} />
        </Pressable>
      ) : (
        <Heading numberOfLines={2}>{title}</Heading>
      )}
      {description ? (
        <Muted size={14} style={{ marginTop: 6 }}>
          {description}
        </Muted>
      ) : null}
      {children ? <View style={styles.headerBody}>{children}</View> : null}
    </View>
  )
}

/**
 * Vodorovná police: nadpis, vpravo „Zobrazit vše ›“, položky zaskakují na
 * začátek a sahají až k okrajům displeje.
 */
export function Shelf({
  title,
  onShowAll,
  step,
  children,
  first = false,
  grid = false,
}: {
  title?: string
  onShowAll?: () => void
  /** Šířka položky + mezera – zaskakování. */
  step?: number
  children: ReactNode
  first?: boolean
  /** Obsah je mřížka (telefon na výšku) – bez vodorovného posouvání. */
  grid?: boolean
}) {
  const { t } = useTranslation()
  const { insets } = useLayout()
  return (
    <View style={first ? undefined : styles.shelf}>
      {title ? (
        <View style={styles.shelfHead}>
          <SectionTitle numberOfLines={1} style={{ flexShrink: 1 }}>
            {title}
          </SectionTitle>
          {onShowAll ? (
            <Pressable onPress={onShowAll} style={({ pressed }) => [styles.link, pressed && { opacity: 0.6 }]} hitSlop={8}>
              <Body size={13} style={{ color: ph.primary, fontFamily: fonts.bodyMedium }}>
                {t('video.list.showAll')}
              </Body>
              <ChevronRightIcon color={ph.primary} size={16} />
            </Pressable>
          ) : null}
        </View>
      ) : null}
      {grid ? children : (
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        snapToInterval={step}
        decelerationRate={step ? 'fast' : 'normal'}
        style={{ marginLeft: -(sp.md + insets.left), marginRight: -(sp.md + insets.right) }}
        contentContainerStyle={[styles.shelfItems, { paddingLeft: sp.md + insets.left, paddingRight: sp.md + insets.right }]}
      >
        {children}
      </ScrollView>
      )}
    </View>
  )
}

const styles = StyleSheet.create({
  frame: { flex: 1 },
  scroll: { flex: 1 },
  content: {},
  back: { flexDirection: 'row', alignItems: 'center', gap: sp.sm, marginBottom: sp.md, alignSelf: 'flex-start' },
  header: { marginBottom: sp.lg },
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: 6, alignSelf: 'flex-start' },
  panel: {
    padding: sp.md,
    borderRadius: pr['3xl'],
    borderWidth: 1,
    borderColor: ph.glassEdge,
    backgroundColor: ph.glass,
  },
  headerBody: { marginTop: sp.md, gap: sp.sm },
  shelf: { marginTop: sp.xl },
  shelfHead: { flexDirection: 'row', alignItems: 'flex-end', justifyContent: 'space-between', gap: sp.md, marginBottom: sp.sm + 4 },
  link: { flexDirection: 'row', alignItems: 'center', gap: 2 },
  shelfItems: { gap: sp.md - 4 },
})
