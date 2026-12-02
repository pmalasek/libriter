import { useEffect, useState, type ReactNode } from 'react'
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type TextInputProps } from 'react-native'
import * as Device from 'expo-device'
import { useTranslation } from 'react-i18next'
import { ArrowRightIcon, EyeIcon, EyeOffIcon, QrCodeIcon, ServerIcon, ShieldAlertIcon } from 'lucide-react-native'
import { apiFetch, ApiError, setAuthToken, type AuthResponse, type MobileToken } from 'sceniter-shared'
import { useAuth } from '@/auth/AuthProvider'
import { Glow } from '@/components/Glow'
import { InsecureNotice } from '@/components/InsecureNotice'
import { useLayout } from '@/lib/device'
import { displayServer, hasServerScheme, isInsecure, isLocalHost, isServer, serverCandidates } from '@/lib/serverUrl'
import { loadRecentServers } from '@/lib/storage'
import { colors, fonts, ph, pr, sp } from '@/theme'
import { Body, GlassCard, Heading, Muted, PButton } from './ui'

/** Pole formuláře: popisek nad vstupem (přihlášení v Libriteru). */
function Field({ label, right, ...input }: TextInputProps & { label: string; right?: ReactNode }) {
  return (
    <View style={styles.field}>
      <Muted>{label}</Muted>
      <View style={styles.inputWrap}>
        <TextInput placeholderTextColor={ph.mutedForeground} selectionColor={ph.primary} style={styles.input} {...input} />
        {right}
      </View>
    </View>
  )
}

function TextLink({ icon: Icon, label, onPress }: { icon: typeof ServerIcon; label: string; onPress: () => void }) {
  return (
    <Pressable onPress={onPress} hitSlop={8} style={({ pressed }) => [styles.link, pressed && { opacity: 0.6 }]} accessibilityRole="button">
      <Icon size={16} color={ph.primary} />
      <Body size={14} medium style={{ color: ph.primary }}>
        {label}
      </Body>
    </Pressable>
  )
}

/** Krok 1 na telefonu: adresa serveru, naposledy použité jako řádky. */
function ServerForm() {
  const { t } = useTranslation()
  const { server, setServer } = useAuth()
  const [recent, setRecent] = useState<string[]>([])
  const [value, setValue] = useState(server ? displayServer(server) : '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    void loadRecentServers().then((list) => setRecent(server && !list.includes(server) ? [server, ...list] : list))
  }, [server])

  async function connect(input: string) {
    const candidates = serverCandidates(input)
    if (candidates.length === 0 || busy) return
    setBusy(true)
    setError(null)
    try {
      for (const url of candidates) {
        if (await isServer(url)) {
          await setServer(url)
          return
        }
      }
      setError(!hasServerScheme(input) && !isLocalHost(input) ? t('video.tv.pair.httpsError') : t('video.tv.pair.serverError'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      {recent.length > 0 ? (
        <View style={styles.recent}>
          <Muted>{t('video.tv.pair.recentServers')}</Muted>
          {recent.map((url) => (
            <Pressable
              key={url}
              disabled={busy}
              onPress={() => void connect(url)}
              style={({ pressed }) => [styles.recentRow, pressed && { backgroundColor: ph.muted }]}
              accessibilityRole="button"
            >
              {isInsecure(url) ? <ShieldAlertIcon size={18} color={ph.primary} /> : <ServerIcon size={18} color={ph.mutedForeground} />}
              <Body medium numberOfLines={1} style={{ flex: 1 }}>
                {displayServer(url)}
              </Body>
              <ArrowRightIcon size={16} color={ph.mutedForeground} />
            </Pressable>
          ))}
        </View>
      ) : null}
      <Field
        label={t('video.tv.pair.serverTitle')}
        value={value}
        onChangeText={setValue}
        placeholder={t('video.tv.pair.serverPlaceholder')}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        returnKeyType="go"
        onSubmitEditing={() => void connect(value)}
      />
      <Muted size={12} style={{ marginTop: -8, marginBottom: sp.md }}>
        {t('video.tv.pair.serverHint')}
      </Muted>
      {isInsecure(value) ? <InsecureNotice style={{ marginBottom: sp.md }} /> : null}
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <PButton
        size="lg"
        icon={ArrowRightIcon}
        label={busy ? t('video.tv.pair.connecting') : t('video.tv.pair.connect')}
        loading={busy}
        disabled={!value.trim()}
        onPress={() => void connect(value)}
      />
    </>
  )
}

/**
 * Krok 2 na telefonu: jméno a heslo. Přihlašovací token (72 h) se hned
 * vymění za dlouhodobý mobilní token s názvem zařízení – stejně jako
 * v mobilním Libriteru; do úložiště jde jen ten mobilní.
 */
function LoginForm({ onCode }: { onCode: () => void }) {
  const { t } = useTranslation()
  const { server, signIn, changeServer } = useAuth()
  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [visible, setVisible] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function submit() {
    if (busy || !login.trim() || !password) return
    setBusy(true)
    setError(null)
    try {
      const auth = await apiFetch<AuthResponse>('/auth/login', {
        method: 'POST',
        anonymous: true,
        json: { login: login.trim(), password },
      })
      setAuthToken(auth.token)
      const name = Device.deviceName || Device.modelName || 'Phone'
      let mobile: MobileToken
      try {
        mobile = await apiFetch<MobileToken>('/auth/mobile-token', {
          method: 'POST',
          headers: { 'X-Device-Name': encodeURIComponent(name) },
          json: { device_name: name },
        })
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) throw new Error(t('video.tv.pair.serverTooOld'))
        throw e
      }
      await signIn({ token: mobile.token, user: auth.user })
    } catch (e) {
      setAuthToken(null)
      setError(e instanceof Error ? e.message : String(e))
      setBusy(false)
    }
  }

  return (
    <>
      <View style={styles.serverRow}>
        <ServerIcon size={16} color={ph.mutedForeground} />
        <Muted size={14} numberOfLines={1} style={{ flex: 1 }}>
          {displayServer(server ?? '')}
        </Muted>
      </View>
      {server && isInsecure(server) ? <InsecureNotice style={{ marginBottom: sp.md }} /> : null}
      <Field
        label={t('auth.login.identifier')}
        value={login}
        onChangeText={setLogin}
        autoCapitalize="none"
        autoCorrect={false}
        autoComplete="username"
        textContentType="username"
        returnKeyType="next"
      />
      <Field
        label={t('auth.login.password')}
        value={password}
        onChangeText={setPassword}
        secureTextEntry={!visible}
        autoCapitalize="none"
        autoCorrect={false}
        autoComplete="current-password"
        textContentType="password"
        returnKeyType="go"
        onSubmitEditing={() => void submit()}
        right={
          <Pressable onPress={() => setVisible((v) => !v)} hitSlop={10} accessibilityRole="button" accessibilityLabel={t('video.tv.pair.showPassword')}>
            {visible ? <EyeOffIcon size={18} color={ph.mutedForeground} /> : <EyeIcon size={18} color={ph.mutedForeground} />}
          </Pressable>
        }
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <PButton
        size="lg"
        label={busy ? t('auth.login.submitting') : t('auth.login.submit')}
        loading={busy}
        disabled={!login.trim() || !password}
        onPress={() => void submit()}
      />
      <View style={styles.links}>
        <TextLink icon={QrCodeIcon} label={t('video.tv.pair.pairWithCode')} onPress={onCode} />
        <TextLink icon={ServerIcon} label={t('video.tv.pair.changeServer')} onPress={changeServer} />
      </View>
    </>
  )
}

/**
 * Přihlášení na telefonu ve stylu Libriteru: vlnité linky v pozadí a jedna
 * skleněná karta s názvem aplikace a formulářem (server, pak jméno a heslo).
 */
export function PairPhone({ onCode }: { onCode: () => void }) {
  const { t } = useTranslation()
  const { status } = useAuth()
  const { insets } = useLayout()
  return (
    <KeyboardAvoidingView style={styles.root} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      <Glow />
      <ScrollView
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={[styles.content, { paddingTop: insets.top + sp.xl, paddingBottom: insets.bottom + sp.xl }]}
      >
        <GlassCard glow style={styles.card}>
          <Heading size={34}>Sceniter</Heading>
          <Muted size={15} style={styles.subtitle}>
            {status === 'needsServer' ? t('video.tv.pair.serverTitle') : t('auth.login.description')}
          </Muted>
          {status === 'needsServer' ? <ServerForm /> : <LoginForm onCode={onCode} />}
        </GlassCard>
        <Muted size={12} style={styles.footer}>
          {t('auth.shell.tagline')}
        </Muted>
      </ScrollView>
    </KeyboardAvoidingView>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.bg },
  content: { flexGrow: 1, justifyContent: 'center', paddingHorizontal: sp.md },
  card: { width: '100%', maxWidth: 480, alignSelf: 'center' },
  subtitle: { marginTop: 4, marginBottom: sp.lg },
  field: { gap: sp.xs, marginBottom: sp.md },
  inputWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: sp.sm,
    borderRadius: pr.lg,
    borderWidth: 1,
    borderColor: ph.border,
    backgroundColor: ph.card,
    paddingHorizontal: sp.md,
  },
  input: { flex: 1, color: ph.foreground, fontFamily: fonts.body, fontSize: 16, paddingVertical: 12 },
  error: { color: ph.destructive, fontFamily: fonts.body, fontSize: 14, marginBottom: sp.md },
  recent: { gap: sp.xs, marginBottom: sp.md },
  recentRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: sp.sm + 4,
    paddingHorizontal: sp.md,
    paddingVertical: 12,
    borderRadius: pr.lg,
    borderWidth: 1,
    borderColor: ph.border,
    backgroundColor: ph.card,
  },
  serverRow: { flexDirection: 'row', alignItems: 'center', gap: sp.sm, marginBottom: sp.md },
  links: { marginTop: sp.lg, gap: sp.md, alignItems: 'flex-start' },
  link: { flexDirection: 'row', alignItems: 'center', gap: sp.sm },
  footer: { textAlign: 'center', marginTop: sp.lg },
})
