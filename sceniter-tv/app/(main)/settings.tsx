import { useState, type ReactNode } from 'react'
import { Platform, ScrollView, StyleSheet, View } from 'react-native'
import Constants from 'expo-constants'
import { reloadAppAsync } from 'expo'
import { COLOR_SCHEMES, UI_LANGUAGES, UI_LANGUAGE_NAMES, colorSchemeLabel, type ColorScheme } from 'sceniter-shared'
import { useTranslation } from 'react-i18next'
import { LogOutIcon, ServerIcon } from 'lucide-react-native'
import { accountLanguage, useAuth } from '@/auth/AuthProvider'
import { Button } from '@/components/Button'
import { InsecureNotice } from '@/components/InsecureNotice'
import { T } from '@/components/T'
import { isTV } from '@/lib/device'
import { usePrefs } from '@/lib/prefs'
import { SettingsPhone } from '@/phone/SettingsPhone'
import { isInsecure } from '@/lib/serverUrl'
import type { SubtitleMode, SubtitleSize } from '@/lib/storage'
import { saveTheme } from '@/lib/theme'
import { colors, colorScheme, px, radius, safe } from '@/theme'

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <View style={styles.section}>
      <T variant="section" style={{ marginBottom: px(20) }}>
        {title}
      </T>
      {children}
    </View>
  )
}

/** Nastavení: na telefonu vlastní rozložení (src/phone/SettingsPhone.tsx). */
export default function SettingsScreen() {
  return isTV ? <SettingsTV /> : <SettingsPhone />
}

function SettingsTV() {
  const { t } = useTranslation()
  const { user, server, signOut, changeServer, language, setLanguage } = useAuth()
  const { prefs, update } = usePrefs()
  const [reloading, setReloading] = useState(false)

  // Barvy jsou ve stylech celé aplikace – nové téma se projeví po novém
  // načtení. Uložit se musí dřív, než se aplikace načte znovu.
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

  return (
    <ScrollView contentContainerStyle={styles.root}>
      <T variant="title" style={{ marginBottom: px(48) }}>
        {t('video.tv.settings.title')}
      </T>

      <Section title={t('video.tv.settings.subtitles')}>
        <T dim style={styles.label}>
          {t('video.tv.settings.subtitlesDefault')}
        </T>
        <View style={styles.options}>
          {modes.map((m, i) => (
            <Button key={m.key} label={m.label} selected={prefs.subtitles === m.key} hasTVPreferredFocus={i === 0} onPress={() => update({ subtitles: m.key })} />
          ))}
        </View>
        <T dim style={[styles.label, { marginTop: px(32) }]}>
          {t('video.tv.settings.subtitleSize')}
        </T>
        <View style={styles.options}>
          {sizes.map((s) => (
            <Button key={s.key} label={s.label} selected={prefs.subtitleSize === s.key} onPress={() => update({ subtitleSize: s.key })} />
          ))}
        </View>
      </Section>

      {/* Apple TV (AVPlayer) umí AC3/E-AC3 vždy a 5.1 bere, kdykoli ho video
          v daném jazyce má; jde jen vynutit stereo. Na Android TV záleží na
          podpoře TV či receiveru, proto je průchod 5.1 volitelný (výchozí vypnuto). */}
      {Platform.OS === 'ios' && isTV ? (
        <Section title={t('video.tv.settings.audio')}>
          <View style={styles.options}>
            <Button label={t('video.tv.settings.stereoAuto')} selected={!prefs.forceStereo} onPress={() => update({ forceStereo: false })} />
            <Button label={t('video.tv.settings.stereoForce')} selected={prefs.forceStereo} onPress={() => update({ forceStereo: true })} />
          </View>
          <T variant="small" dim style={styles.hint}>
            {t('video.tv.settings.stereoHint')}
          </T>
        </Section>
      ) : null}
      {Platform.OS === 'android' ? (
        <Section title={t('video.tv.settings.audio')}>
          <T dim style={styles.label}>
            {t('video.tv.settings.surround')}
          </T>
          <View style={styles.options}>
            <Button label={t('video.tv.settings.surroundOff')} selected={!prefs.surround} onPress={() => update({ surround: false })} />
            <Button label={t('video.tv.settings.surroundOn')} selected={prefs.surround} onPress={() => update({ surround: true })} />
          </View>
          <T variant="small" dim style={styles.hint}>
            {t('video.tv.settings.surroundHint')}
          </T>
        </Section>
      ) : null}

      {/* Jazyk se mění hned – texty se překreslí bez nového načtení. Názvy
          jazyků v nich samotných, ať je najde i ten, kdo omylem zvolil cizí. */}
      <Section title={t('video.tv.settings.language')}>
        <View style={styles.options}>
          <Button
            label={t('video.tv.settings.languageAccount', { name: UI_LANGUAGE_NAMES[accountLanguage(user)] })}
            selected={language === null}
            onPress={() => void setLanguage(null)}
          />
          {UI_LANGUAGES.map((lang) => (
            <Button key={lang} label={UI_LANGUAGE_NAMES[lang]} selected={language === lang} onPress={() => void setLanguage(lang)} />
          ))}
        </View>
      </Section>

      <Section title={t('video.tv.settings.appearance')}>
        <View style={styles.options}>
          {COLOR_SCHEMES.map((scheme) => (
            <Button
              key={scheme.value}
              label={colorSchemeLabel(scheme.value)}
              selected={colorScheme === scheme.value}
              onPress={() => void changeTheme(scheme.value)}
            />
          ))}
        </View>
        {reloading ? (
          <T dim style={{ marginTop: px(16) }}>
            {t('video.tv.settings.themeReload')}
          </T>
        ) : null}
      </Section>

      <Section title={t('video.tv.settings.account')}>
        <View style={styles.card}>
          <T variant="bodyMedium">{t('video.tv.settings.signedInAs', { name: user?.display_name ?? '' })}</T>
          <T dim>{user?.email}</T>
          <T dim style={{ marginTop: px(16) }}>
            {t('video.tv.settings.server')}: {server}
          </T>
          {server && isInsecure(server) ? <InsecureNotice style={{ marginTop: px(12) }} /> : null}
        </View>
        <View style={[styles.options, { marginTop: px(24) }]}>
          <Button icon={LogOutIcon} label={t('video.tv.settings.signOut')} onPress={() => void signOut()} />
          <Button
            icon={ServerIcon}
            label={t('video.tv.pair.changeServer')}
            onPress={() => {
              void signOut().then(changeServer)
            }}
          />
        </View>
      </Section>

      <Section title={t('video.tv.settings.about')}>
        <T dim>Sceniter TV · {t('video.tv.settings.version', { version: Constants.expoConfig?.version ?? '?' })}</T>
      </Section>
    </ScrollView>
  )
}

const styles = StyleSheet.create({
  root: { paddingHorizontal: safe.x, paddingTop: safe.y, paddingBottom: px(120), maxWidth: px(1500) },
  section: { marginBottom: px(64) },
  label: { marginBottom: px(16) },
  hint: { marginTop: px(16), maxWidth: px(1100) },
  options: { flexDirection: 'row', flexWrap: 'wrap', gap: px(16) },
  card: { padding: px(32), borderRadius: radius.card, backgroundColor: colors.surface, alignSelf: 'flex-start', minWidth: px(800) },
})
