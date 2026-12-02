import { useState, type ReactNode } from 'react'
import { Pressable, ScrollView, StyleSheet, View } from 'react-native'
import { Image } from 'expo-image'
import { useTranslation } from 'react-i18next'
import { isTV } from '@/lib/device'
import { BackLink, Screen } from '@/phone/Screen'
import { ActionRow, Badge, Body, Card, GlassCard, Heading, HeroLayout, Muted, SectionTitle } from '@/phone/ui'
import { ph, pr, px, safe, sp } from '@/theme'
import { Backdrop } from './Backdrop'
import { T } from './T'

interface DetailProps {
  backdrop?: string
  eyebrow?: string
  title: string
  meta?: string
  overview?: string
  actions: ReactNode
  children?: ReactNode
}

/**
 * Kostra detailu titulu: název, metadata a popis, pod nimi akce a řady
 * (díly, obsazení, podobné).
 *
 * Televize: backdrop přes celou obrazovku, text vlevo. Telefon: viz DetailPhone.
 */
export function DetailLayout(props: DetailProps) {
  return isTV ? <DetailTV {...props} /> : <DetailPhone {...props} />
}

function DetailTV({ backdrop, eyebrow, title, meta, overview, actions, children }: DetailProps) {
  return (
    <View style={styles.root}>
      <Backdrop uri={backdrop} strength="strong" />
      <ScrollView contentContainerStyle={styles.content} showsVerticalScrollIndicator={false}>
        <View style={styles.head}>
          {eyebrow ? (
            <T variant="section" dim>
              {eyebrow}
            </T>
          ) : null}
          <T variant="hero" numberOfLines={2}>
            {title}
          </T>
          {meta ? (
            <T variant="caption" dim style={{ marginTop: px(16) }}>
              {meta}
            </T>
          ) : null}
          {overview ? (
            <T dim numberOfLines={5} style={styles.overview}>
              {overview}
            </T>
          ) : null}
          <View style={styles.actions}>{actions}</View>
        </View>
        {children}
      </ScrollView>
    </View>
  )
}

/** Metadata (rok · délka · žánry · ★) jako štítky – hodnocení zvýrazněné. */
function MetaBadges({ meta }: { meta: string }) {
  const parts = meta.split(/\s+·\s+/).filter(Boolean)
  return (
    <View style={phone.badges}>
      {parts.map((p) => (
        <Badge key={p} label={p} variant={p.startsWith('★') ? 'highlight' : 'secondary'} />
      ))}
    </View>
  )
}

/** Popis na 4 řádky a „Zobrazit více“ – jako ExpandableText v Libriteru. */
function Overview({ text }: { text: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [long, setLong] = useState(false)
  return (
    <Card style={phone.about}>
      <SectionTitle style={{ marginBottom: 6 }}>{t('video.detail.overviewLabel')}</SectionTitle>
      <Body
        size={14}
        numberOfLines={open ? undefined : 4}
        onTextLayout={(e) => !open && setLong(e.nativeEvent.lines.length >= 4)}
        style={{ color: ph.secondaryForeground }}
      >
        {text}
      </Body>
      {long || open ? (
        <Pressable onPress={() => setOpen((o) => !o)} hitSlop={8} accessibilityRole="button" accessibilityState={{ expanded: open }}>
          <Body size={13} medium style={{ color: ph.primary, marginTop: 6 }}>
            {t(open ? 'layout.expandableText.less' : 'layout.expandableText.more')}
          </Body>
        </Pressable>
      ) : null}
    </Card>
  )
}

/**
 * Telefon podle detailu knihy v Libriteru: odkaz Zpět, skleněná karta
 * s obrázkem 16:9, názvem, štítky a akcemi, pod ní karta s popisem a police.
 * Bezpečnou zónu drží rám – obsah při posouvání nejede pod hodiny.
 */
function DetailPhone({ backdrop, eyebrow, title, meta, overview, actions, children }: DetailProps) {
  return (
    <Screen>
      <BackLink />
      <GlassCard glow backdrop={backdrop}>
        <HeroLayout
          image={
            backdrop ? (
              <View style={phone.image}>
                <Image source={backdrop} style={StyleSheet.absoluteFill} contentFit="cover" cachePolicy="memory-disk" transition={150} />
              </View>
            ) : null
          }
        >
          <Heading size={26}>{title}</Heading>
          {eyebrow ? (
            <Muted size={14} style={phone.tagline}>
              {eyebrow}
            </Muted>
          ) : null}
          {meta ? <MetaBadges meta={meta} /> : null}
          <ActionRow style={phone.actions}>{actions}</ActionRow>
        </HeroLayout>
      </GlassCard>
      {overview ? <Overview text={overview} /> : null}
      {children}
    </Screen>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  content: { paddingTop: px(260), paddingBottom: px(120) },
  head: { paddingHorizontal: safe.x, marginBottom: px(56), maxWidth: px(1300) },
  overview: { marginTop: px(22), maxWidth: px(1150) },
  actions: { flexDirection: 'row', gap: px(24), marginTop: px(44) },
})

const phone = StyleSheet.create({
  image: { aspectRatio: 16 / 9, borderRadius: pr.xl, overflow: 'hidden', marginBottom: sp.md, backgroundColor: 'rgba(0,0,0,0.25)' },
  tagline: { marginTop: 4, fontStyle: 'italic' },
  badges: { flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginTop: sp.sm + 4 },
  actions: { marginTop: sp.lg - 4 },
  about: { marginTop: sp.lg },
})
