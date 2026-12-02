import { Fragment, useState, type ReactNode } from 'react'
import { Pressable, StyleSheet, View } from 'react-native'
import Constants from 'expo-constants'
import { reloadAppAsync } from 'expo'
import { useTranslation } from 'react-i18next'
import { LogOutIcon, ServerIcon, type LucideIcon } from 'lucide-react-native'
import { COLOR_SCHEMES, UI_LANGUAGES, UI_LANGUAGE_NAMES, colorSchemeLabel, type ColorScheme } from 'sceniter-shared'
import { accountLanguage, useAuth } from '@/auth/AuthProvider'
import { InsecureNotice } from '@/components/InsecureNotice'
import { usePrefs } from '@/lib/prefs'
import { isInsecure } from '@/lib/serverUrl'
import type { SubtitleMode, SubtitleSize } from '@/lib/storage'
import { saveTheme } from '@/lib/theme'
import { colorScheme, ph, pr, sp } from '@/theme'
import { PageHeader, Screen } from './Screen'
import { Body, Card, Chip, Muted, SectionTitle } from './ui'

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <View style={styles.section}>
      <SectionTitle style={styles.sectionTitle}>{title}</SectionTitle>
      {children}
    </View>
  )
}

function Chips({ children }: { children: ReactNode }) {
  return <View style={styles.chips}>{children}</View>
}

/** Řádek skupiny akcí: ikona a text, při stisku tlumené pozadí (Více v Libriteru). */
function ActionRow({ icon: Icon, label, onPress, danger }: { icon: LucideIcon; label: string; onPress: () => void; danger?: boolean }) {
  return (
    <Pressable onPress={onPress} accessibilityRole="button" style={({ pressed }) => [styles.row, pressed && { backgroundColor: ph.muted }]}>
      <Icon size={20} color={danger ? ph.destructive : ph.foreground} strokeWidth={2} />
      <Body medium style={danger ? { color: ph.destructive } : undefined}>
        {label}
      </Body>
    </Pressable>
  )
}

/**
 * Nastavení na telefonu podle záložky Více v Libriteru: hlavička s účtem,
 * volby jako čipy v kartách, akce účtu jako seskupené řádky, dole verze.
 */
export function SettingsPhone() {
  const { t } = useTranslation()
  const { user, server, signOut, changeServer, language, setLanguage } = useAuth()
  const { prefs, update } = usePrefs()
  const [reloading, setReloading] = useState(false)

  // Barvy jsou ve stylech celé aplikace – nové téma se projeví po novém načtení.
  async function changeTheme(scheme: ColorScheme) {
    if (scheme === colorScheme || reloading) return
    setReloading(true)
    await saveTheme(scheme)
    try {
      await reloadAppAsync('theme')
    } catch {
      // Bez nového načtení se téma použije při příštím spuštění (hláška zůstane).
    }
  }

  const modes: { key: SubtitleMode; label: string }[] = [
    { key: 'off', label: t('video.tv.settings.subtitlesNever') },
    { key: 'language', label: t('video.tv.settings.subtitlesLanguage') },
  ]
  const sizes: { key: SubtitleSize; label: string }[] = [
    { key: 'small', label: t('video.tv.settings.small') },
    { key: 'medium', label: t('video.tv.settings.medium') },
    { key: 'large', label: t('video.tv.settings.large') },
  ]
  const actions = [
    { icon: ServerIcon, label: t('video.tv.pair.changeServer'), onPress: () => void signOut().then(changeServer) },
    { icon: LogOutIcon, label: t('video.tv.settings.signOut'), onPress: () => void signOut(), danger: true },
  ]

  return (
    <Screen tabs>
      <PageHeader eyebrow={t('video.tv.nav.settings')} title={user?.display_name ?? ''} description={user?.email} />

      <Section title={t('video.tv.settings.subtitles')}>
        <Card style={styles.card}>
          <Muted>{t('video.tv.settings.subtitlesDefault')}</Muted>
          <Chips>
            {modes.map((m) => (
              <Chip key={m.key} label={m.label} selected={prefs.subtitles === m.key} onPress={() => update({ subtitles: m.key })} />
            ))}
          </Chips>
          <Muted style={{ marginTop: sp.sm }}>{t('video.tv.settings.subtitleSize')}</Muted>
          <Chips>
            {sizes.map((s) => (
              <Chip key={s.key} label={s.label} selected={prefs.subtitleSize === s.key} onPress={() => update({ subtitleSize: s.key })} />
            ))}
          </Chips>
        </Card>
      </Section>

      {/* Názvy jazyků v nich samotných, ať je najde i ten, kdo omylem zvolil cizí. */}
      <Section title={t('video.tv.settings.language')}>
        <Card style={styles.card}>
          <Chips>
            <Chip
              label={t('video.tv.settings.languageAccount', { name: UI_LANGUAGE_NAMES[accountLanguage(user)] })}
              selected={language === null}
              onPress={() => void setLanguage(null)}
            />
            {UI_LANGUAGES.map((lang) => (
              <Chip key={lang} label={UI_LANGUAGE_NAMES[lang]} selected={language === lang} onPress={() => void setLanguage(lang)} />
            ))}
          </Chips>
        </Card>
      </Section>

      <Section title={t('video.tv.settings.appearance')}>
        <Card style={styles.card}>
          <Chips>
            {COLOR_SCHEMES.map((scheme) => (
              <Chip
                key={scheme.value}
                label={colorSchemeLabel(scheme.value)}
                selected={colorScheme === scheme.value}
                onPress={() => void changeTheme(scheme.value)}
              />
            ))}
          </Chips>
          {reloading ? <Muted>{t('video.tv.settings.themeReload')}</Muted> : null}
        </Card>
      </Section>

      <Section title={t('video.tv.settings.account')}>
        <Card style={styles.card}>
          <View style={styles.value}>
            <Muted>{t('video.tv.settings.server')}</Muted>
            <Body size={14} numberOfLines={1} style={{ flexShrink: 1 }}>
              {server?.replace(/^https?:\/\//, '')}
            </Body>
          </View>
          {server && isInsecure(server) ? <InsecureNotice /> : null}
        </Card>
        <View style={[styles.group, { marginTop: sp.sm + 4 }]}>
          {actions.map((a, i) => (
            <Fragment key={a.label}>
              {i > 0 ? <View style={styles.separator} /> : null}
              <ActionRow {...a} />
            </Fragment>
          ))}
        </View>
      </Section>

      <Muted size={12} style={styles.footer}>
        Sceniter · {t('video.tv.settings.version', { version: Constants.expoConfig?.version ?? '?' })}
      </Muted>
    </Screen>
  )
}

const styles = StyleSheet.create({
  section: { marginBottom: sp.lg },
  sectionTitle: { fontSize: 15, marginBottom: sp.sm },
  card: { gap: 10 },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: sp.sm },
  value: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: sp.md },
  group: { backgroundColor: ph.card, borderWidth: 1, borderColor: ph.border, borderRadius: pr['2xl'], overflow: 'hidden' },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: sp.md, paddingVertical: 14 },
  separator: { height: StyleSheet.hairlineWidth, backgroundColor: ph.border },
  footer: { textAlign: 'center', marginTop: sp.sm },
})
