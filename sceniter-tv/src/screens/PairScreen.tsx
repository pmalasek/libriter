import { useCallback, useEffect, useRef, useState } from 'react'
import { StyleSheet, TextInput, View } from 'react-native'
import { LinearGradient } from 'expo-linear-gradient'
import * as Device from 'expo-device'
import QRCode from 'react-native-qrcode-svg'
import { useTranslation } from 'react-i18next'
import { ArrowRightIcon, KeyRoundIcon, RefreshCwIcon, ServerIcon, ShieldAlertIcon } from 'lucide-react-native'
import { apiFetch, ApiError, type DeviceStart, type DeviceTokenResponse } from 'sceniter-shared'
import { useAuth } from '@/auth/AuthProvider'
import { Button } from '@/components/Button'
import { InsecureNotice } from '@/components/InsecureNotice'
import { T } from '@/components/T'
import { isTV } from '@/lib/device'
import { PairPhone } from '@/phone/PairPhone'
import { useDownFromInput } from '@/lib/inputEscape'
import type { TVView } from '@/lib/tv'
import { displayServer, hasServerScheme, isInsecure, isLocalHost, isServer, serverCandidates } from '@/lib/serverUrl'
import { loadRecentServers } from '@/lib/storage'
import { colors, fonts, px, radius, safe } from '@/theme'

/** Pozadí přihlašovacích obrazovek – tmavé s tyrkysovou září značky. */
function Glow() {
  return (
    <LinearGradient
      colors={[colors.brandDeep, colors.surface, colors.bg]}
      locations={[0, 0.5, 1]}
      start={{ x: 0, y: 0 }}
      end={{ x: 0.9, y: 1 }}
      style={StyleSheet.absoluteFill}
    />
  )
}

/**
 * Krok 1: adresa serveru. Naposledy použité servery jsou nahoře jako
 * tlačítka (stačí OK); novou adresu stačí zadat bez https://. Bez schématu
 * se http:// zkouší jen u adres v místní síti – veřejný server bez HTTPS
 * musí uživatel zadat s http:// výslovně (a uvidí varování).
 */
function ServerStep() {
  const { t } = useTranslation()
  const { server, setServer } = useAuth()
  const [recent, setRecent] = useState<string[]>([])
  const [value, setValue] = useState(server ? displayServer(server) : '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // Šipka dolů z pole na Připojit (EditText ji sám nepustí).
  const connectRef = useRef<TVView>(null)
  const escape = useDownFromInput(() => connectRef.current)

  useEffect(() => {
    void loadRecentServers().then((list) => {
      // Server z dřívější verze aplikace (před seznamem) taky nabídnout.
      setRecent(server && !list.includes(server) ? [server, ...list] : list)
    })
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
      // Veřejná adresa bez schématu se zkoušela jen přes https – poradit http://.
      setError(
        !hasServerScheme(input) && !isLocalHost(input) ? t('video.tv.pair.httpsError') : t('video.tv.pair.serverError'),
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <View style={styles.center}>
      <ServerIcon size={px(72)} color={colors.accent} />
      <T variant="title" style={styles.heading}>
        {t('video.tv.pair.serverTitle')}
      </T>
      {recent.length > 0 ? (
        <View style={styles.recent}>
          <T dim style={styles.recentLabel}>
            {t('video.tv.pair.recentServers')}
          </T>
          {recent.map((url, i) => (
            <Button
              key={url}
              icon={isInsecure(url) ? ShieldAlertIcon : ServerIcon}
              label={displayServer(url)}
              primary={i === 0}
              hasTVPreferredFocus={i === 0}
              disabled={busy}
              onPress={() => void connect(url)}
            />
          ))}
          {recent.some(isInsecure) ? <InsecureNotice text={t('video.tv.pair.insecureRecent')} /> : null}
        </View>
      ) : null}
      <T dim style={styles.hint}>
        {t('video.tv.pair.serverHint')}
      </T>
      <TextInput
        value={value}
        onChangeText={setValue}
        placeholder={t('video.tv.pair.serverPlaceholder')}
        placeholderTextColor={colors.textFaint}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        returnKeyType="go"
        onSubmitEditing={() => void connect(value)}
        onFocus={escape.onFocus}
        onBlur={escape.onBlur}
        hasTVPreferredFocus={recent.length === 0}
        style={styles.input}
      />
      {isInsecure(value) ? <InsecureNotice style={{ marginTop: px(20) }} /> : null}
      {error ? <T style={styles.error}>{error}</T> : null}
      {/* Na telefonu přes celou šířku – obal, protože Pressable v centrovaném sloupci se jinak nenatáhne. */}
      <View style={isTV ? { marginTop: px(40) } : styles.connectPhone}>
        <Button
          ref={connectRef}
          primary={recent.length === 0}
          icon={ArrowRightIcon}
          label={busy ? t('video.tv.pair.connecting') : t('video.tv.pair.connect')}
          disabled={busy}
          onPress={() => void connect(value)}
        />
      </View>
    </View>
  )
}

function formatLeft(sec: number): string {
  const m = Math.floor(sec / 60)
  const s = sec % 60
  return `${m}:${String(s).padStart(2, '0')}`
}

/**
 * Krok 2: párovací kód. Televize ukáže kód a QR s odkazem na /link, uživatel
 * ho potvrdí přihlášený na webu a televize si mezitím opakovaně říká o token.
 */
function CodeStep({ onPassword }: { onPassword?: () => void }) {
  const { t } = useTranslation()
  const { server, signIn, changeServer } = useAuth()
  const [start, setStart] = useState<DeviceStart | null>(null)
  const [left, setLeft] = useState(0)
  const [error, setError] = useState<string | null>(null)
  const [attempt, setAttempt] = useState(0)
  const expired = start !== null && left <= 0

  const restart = useCallback(() => {
    setStart(null)
    setError(null)
    setAttempt((a) => a + 1)
  }, [])

  // Nový kód
  useEffect(() => {
    let cancelled = false
    const name = Device.deviceName || Device.modelName || 'TV'
    apiFetch<DeviceStart>('/auth/device/start', { method: 'POST', json: { device_name: name }, anonymous: true })
      .then((s) => {
        if (cancelled) return
        setStart(s)
        setLeft(s.expires_in)
      })
      .catch((e: unknown) => !cancelled && setError(e instanceof Error ? e.message : String(e)))
    return () => {
      cancelled = true
    }
  }, [attempt])

  // Prošlý kód se sám nahradí novým; když server zrovna neodpovídá (restart),
  // zkusí se to znovu za chvíli – uživatel nemusí nic mačkat.
  useEffect(() => {
    if (expired) restart()
  }, [expired, restart])
  useEffect(() => {
    if (!error) return
    const timer = setTimeout(restart, 5000)
    return () => clearTimeout(timer)
  }, [error, restart])

  // Odpočet platnosti
  useEffect(() => {
    if (!start) return
    const timer = setInterval(() => setLeft((l) => Math.max(0, l - 1)), 1000)
    return () => clearInterval(timer)
  }, [start])

  // Dotazování na token
  const signedIn = useRef(false)
  useEffect(() => {
    if (!start || expired) return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout>
    let interval = start.interval * 1000
    const poll = async () => {
      try {
        const res = await apiFetch<DeviceTokenResponse>('/auth/device/token', {
          method: 'POST',
          json: { device_code: start.device_code },
          anonymous: true,
        })
        if (cancelled || signedIn.current) return
        signedIn.current = true
        await signIn({ token: res.token, user: res.user })
        return
      } catch (e) {
        if (cancelled) return
        if (e instanceof ApiError && e.code === 'auth.device_expired') {
          setLeft(0)
          return
        }
        if (e instanceof ApiError && e.code === 'auth.device_slow_down') interval += 2000
        // auth.device_pending i výpadek sítě: zkusit znovu
      }
      timer = setTimeout(() => void poll(), interval)
    }
    timer = setTimeout(() => void poll(), interval)
    return () => {
      cancelled = true
      clearTimeout(timer)
    }
  }, [expired, signIn, start])

  const host = displayServer(server ?? '')
  const link = start ? `${server}${start.verification_path}?code=${encodeURIComponent(start.user_code)}` : ''

  return (
    <View style={styles.pair}>
      <View style={styles.pairText}>
        <T variant="hero">{t('video.tv.pair.title')}</T>
        <T variant="section" dim style={{ marginTop: px(48) }}>
          {t('video.tv.pair.step1')}
        </T>
        <T variant="title" style={{ color: colors.accent, marginTop: px(8) }}>
          {host}/link
        </T>
        {isInsecure(server ?? '') ? <InsecureNotice style={{ marginTop: px(16) }} /> : null}
        <T variant="section" dim style={{ marginTop: px(36) }}>
          {t('video.tv.pair.step2')}
        </T>
        <View style={styles.codeBox}>
          <T style={styles.code}>{start && !expired ? start.user_code : '····-····'}</T>
        </View>
        {error ? (
          <T style={styles.error}>{error}</T>
        ) : expired ? (
          <T style={styles.error}>{t('video.tv.pair.expired')}</T>
        ) : start ? (
          <T dim>
            {t('video.tv.pair.waiting')} · {t('video.tv.pair.expires', { time: formatLeft(left) })}
          </T>
        ) : null}
        <View style={styles.actions}>
          {expired || error ? (
            <Button primary icon={RefreshCwIcon} label={t('video.tv.pair.newCode')} onPress={restart} hasTVPreferredFocus />
          ) : null}
          {onPassword ? <Button icon={KeyRoundIcon} label={t('video.tv.pair.usePassword')} onPress={onPassword} /> : null}
          <Button icon={ServerIcon} label={t('video.tv.pair.changeServer')} onPress={changeServer} hasTVPreferredFocus={!expired && !error} />
        </View>
      </View>
      {/* QR kód si telefon sám nenaskenuje. */}
      {isTV ? (
        <View style={styles.qrCol}>
          <View style={styles.qr}>{link && !expired ? <QRCode value={link} size={px(380)} backgroundColor="#FFFFFF" color="#0B0B0F" /> : null}</View>
          <T dim style={{ marginTop: px(28), textAlign: 'center' }}>
            {t('video.tv.pair.scan')}
          </T>
        </View>
      ) : null}
    </View>
  )
}

/**
 * Přihlášení: televize páruje kódem, telefon se přihlásí heslem
 * (src/phone/PairPhone.tsx) a kód má jen jako záložní cestu.
 */
export function PairScreen() {
  const { status } = useAuth()
  const [code, setCode] = useState(false)
  // Nový server vrátí telefon k heslu.
  useEffect(() => {
    if (status === 'needsServer') setCode(false)
  }, [status])
  if (!isTV && !code) return <PairPhone onCode={() => setCode(true)} />
  return (
    <View style={styles.root}>
      <Glow />
      {status === 'needsServer' ? <ServerStep /> : <CodeStep onPassword={isTV ? undefined : () => setCode(false)} />}
    </View>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.bg },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: safe.x },
  heading: { marginTop: px(32), textAlign: 'center' },
  hint: { marginTop: px(16), textAlign: 'center', maxWidth: px(1000) },
  recent: { marginTop: px(40), alignItems: 'center', gap: px(14) },
  recentLabel: { marginBottom: px(4) },
  input: {
    marginTop: px(56),
    // Telefon: přes šířku obsahu (pevných 1000 px z TV návrhu by přeteklo).
    ...(isTV ? { width: px(1000) } : { alignSelf: 'stretch', maxWidth: 520 }),
    height: px(96),
    borderRadius: radius.button,
    backgroundColor: 'rgba(255,255,255,0.1)',
    color: colors.text,
    paddingHorizontal: px(32),
    fontFamily: fonts.bodyMedium,
    fontSize: px(36),
  },
  error: { color: colors.danger, marginTop: px(20) },
  connectPhone: { marginTop: 20, alignSelf: 'stretch', maxWidth: 520 },
  // Telefon: sloupec bez QR (do fáze s přihlášením heslem jen nouzová cesta).
  pair: isTV
    ? { flex: 1, flexDirection: 'row', alignItems: 'center', paddingHorizontal: px(160), gap: px(140) }
    : { flex: 1, justifyContent: 'center', paddingHorizontal: safe.x + 4 },
  pairText: isTV ? { flex: 1 } : {},
  codeBox: {
    alignSelf: 'flex-start',
    marginTop: px(20),
    marginBottom: px(28),
    paddingHorizontal: px(48),
    paddingVertical: px(20),
    borderRadius: radius.card,
    backgroundColor: 'rgba(255,255,255,0.08)',
    borderWidth: px(2),
    borderColor: 'rgba(255,255,255,0.18)',
  },
  code: { fontFamily: fonts.heading, fontSize: isTV ? px(110) : 36, lineHeight: isTV ? px(124) : 44, letterSpacing: isTV ? px(10) : 3, color: colors.text },
  actions: isTV ? { flexDirection: 'row', gap: px(24), marginTop: px(56) } : { gap: 10, marginTop: 28 },
  qrCol: { alignItems: 'center' },
  qr: {
    width: px(440),
    height: px(440),
    borderRadius: px(28),
    backgroundColor: '#FFFFFF',
    alignItems: 'center',
    justifyContent: 'center',
  },
})
