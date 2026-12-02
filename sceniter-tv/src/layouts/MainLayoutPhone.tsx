import { useEffect, useRef } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { Slot, router, usePathname } from 'expo-router'
import { useTranslation } from 'react-i18next'
import { HouseIcon, LibraryBigIcon, SearchIcon, SettingsIcon, type LucideIcon } from 'lucide-react-native'
import { useLibraries } from '@/api/queries'
import { Glow } from '@/components/Glow'
import { useLayout } from '@/lib/device'
import { pathOf, sectionOf } from '@/lib/navItems'
import { colors, fonts, ph, TAB_BAR_HEIGHT } from '@/theme'

type TabKey = 'home' | 'browse' | 'search' | 'settings'

interface Tab {
  key: TabKey
  icon: LucideIcon
  label: string
}

/**
 * Hlavní sekce telefonu: obsah a nad ním spodní lišta jako v mobilním
 * Libriteru – Domů, Procházet (knihovny), Hledat, Nastavení.
 *
 * Procházet otevře naposledy otevřenou knihovnu (jinak první); mezi
 * knihovnami se přepíná štítky nahoře ve výpisu. Záložky se přepínají
 * `replace` – Zpět na Androidu pak vede z kterékoli záložky na Domů a z Domů
 * ven (root layout).
 */
export function MainLayoutPhone() {
  const { t } = useTranslation()
  const { insets } = useLayout()
  const section = sectionOf(usePathname())
  const libraries = useLibraries().data
  const lastLibrary = useRef<string | null>(null)
  useEffect(() => {
    if (section.startsWith('lib:')) lastLibrary.current = section.slice(4)
  }, [section])

  const current: TabKey = section.startsWith('lib:') ? 'browse' : (section as TabKey)
  const tabs: Tab[] = [
    { key: 'home', icon: HouseIcon, label: t('video.nav.home') },
    ...(libraries?.length ? [{ key: 'browse' as const, icon: LibraryBigIcon, label: t('video.nav.browse') }] : []),
    { key: 'search', icon: SearchIcon, label: t('video.nav.search') },
    { key: 'settings', icon: SettingsIcon, label: t('video.tv.nav.settings') },
  ]

  const open = (key: TabKey) => {
    if (key === current) return
    if (key === 'browse') {
      const id = libraries?.some((l) => l.id === lastLibrary.current) ? lastLibrary.current! : libraries?.[0]?.id
      if (id) router.replace(pathOf(`lib:${id}`) as never)
      return
    }
    router.replace(pathOf(key) as never)
  }

  return (
    <View style={styles.root}>
      <Glow />
      <Slot />
      <View
        style={[
          styles.bar,
          { height: TAB_BAR_HEIGHT + insets.bottom, paddingBottom: insets.bottom, paddingLeft: insets.left, paddingRight: insets.right },
        ]}
      >
        {tabs.map(({ key, icon: Icon, label }) => {
          const active = key === current
          const tint = active ? ph.primary : ph.mutedForeground
          return (
            <Pressable
              key={key}
              onPress={() => open(key)}
              accessibilityRole="tab"
              accessibilityState={{ selected: active }}
              accessibilityLabel={label}
              style={({ pressed }) => [styles.tab, pressed && { opacity: 0.7 }]}
            >
              <View style={[styles.pill, active && { backgroundColor: ph.primarySoft }]}>
                <Icon color={tint} size={20} strokeWidth={2} />
              </View>
              <Text numberOfLines={1} style={[styles.label, { color: tint }]}>
                {label}
              </Text>
            </Pressable>
          )
        })}
      </View>
    </View>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.bg },
  bar: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    flexDirection: 'row',
    paddingTop: 6,
    backgroundColor: ph.glassBar,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: ph.glassEdge,
  },
  tab: { flex: 1, alignItems: 'center', gap: 3 },
  pill: { width: 34, height: 28, borderRadius: 10, alignItems: 'center', justifyContent: 'center' },
  label: { fontFamily: fonts.bodyMedium, fontSize: 11 },
})
