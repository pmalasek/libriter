import { Fragment, useEffect } from 'react'
import { AppState, BackHandler, TVEventControl } from 'react-native'
import { SafeAreaProvider } from 'react-native-safe-area-context'
import { Stack, router, usePathname } from 'expo-router'
import * as SplashScreen from 'expo-splash-screen'
import { StatusBar } from 'expo-status-bar'
import { QueryClient, QueryClientProvider, focusManager } from '@tanstack/react-query'
import { I18nextProvider } from 'react-i18next'
import { useFonts } from 'expo-font'
import { BricolageGrotesque_600SemiBold, BricolageGrotesque_700Bold } from '@expo-google-fonts/bricolage-grotesque'
import { Geist_400Regular, Geist_500Medium, Geist_600SemiBold } from '@expo-google-fonts/geist'
import { i18n } from 'sceniter-shared'
import { AuthProvider, useAuth } from '@/auth/AuthProvider'
import { handleSectionBack } from '@/lib/nav'
import { PrefsProvider } from '@/lib/prefs'
import { StartupLoading } from '@/components/States'
import { PairScreen } from '@/screens/PairScreen'
import { isTV } from '@/lib/device'
import { colors, isTVOS } from '@/theme'

/**
 * Výřez a home indikátor jsou jen na telefonu. Na televizi provider vynechat:
 * jeho nativní view přes celou plochu mění, jak Android hledá cíl fokusu –
 * šipka vlevo z první karty na Domů pak nenašla boční menu.
 */
const SafeArea = isTV ? Fragment : SafeAreaProvider

void SplashScreen.preventAutoHideAsync()
SplashScreen.setOptions({ fade: true, duration: 300 })

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      gcTime: 10 * 60_000,
      retry: 1,
    },
  },
})

// Návrat aplikace do popředí = „focus okna“: zastaralé dotazy se obnoví, ať
// Domů a detail ukážou pozici rozkoukanou mezitím na jiném zařízení.
focusManager.setEventListener((setFocused) => {
  const sub = AppState.addEventListener('change', (state) => setFocused(state === 'active'))
  return () => sub.remove()
})

/**
 * Zpět (Menu na Siri Remote, Back na Android TV): o krok zpět v zásobníku,
 * v sekci (i na Domů) nejdřív do bočního menu, z menu na Domů, z menu na Domů
 * pryč z aplikace.
 * Na tvOS musí Menu na domovské obrazovce patřit systému (požadavek App
 * Store) – tam se klávesa uvolní.
 *
 * Na telefonu s Androidem platí totéž bez menu (sekce Zpět nezachytí);
 * iPhone tlačítko Zpět nemá – tam je gesto a tlačítka v aplikaci.
 */
function useBackBehaviour(ready: boolean) {
  const pathname = usePathname()
  const atRoot = pathname === '/' || !ready
  useEffect(() => {
    if (isTVOS) {
      if (atRoot) TVEventControl.disableTVMenuKey()
      else TVEventControl.enableTVMenuKey()
    }
  }, [atRoot])
  useEffect(() => {
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      if (router.canGoBack()) {
        router.back()
        return true
      }
      if (handleSectionBack()) return true
      if (!atRoot) {
        router.replace('/')
        return true
      }
      return false
    })
    return () => sub.remove()
  }, [atRoot])
}

function Root() {
  const { status } = useAuth()
  useBackBehaviour(status === 'ready')

  if (status === 'loading') return <StartupLoading />
  if (status !== 'ready') return <PairScreen />
  return (
    // Na telefonu výchozí přechod: iOS s ním umí gesto zpět od kraje displeje.
    <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.bg }, animation: isTV ? 'fade' : 'default' }}>
      <Stack.Screen name="(main)" />
      <Stack.Screen name="player" options={{ animation: 'fade', contentStyle: { backgroundColor: '#000' } }} />
    </Stack>
  )
}

export default function RootLayout() {
  const [fontsLoaded] = useFonts({
    BricolageGrotesque_600SemiBold,
    BricolageGrotesque_700Bold,
    Geist_400Regular,
    Geist_500Medium,
    Geist_600SemiBold,
  })

  useEffect(() => {
    if (fontsLoaded) void SplashScreen.hideAsync()
  }, [fontsLoaded])

  if (!fontsLoaded) return null

  return (
    <SafeArea>
      <I18nextProvider i18n={i18n}>
        <QueryClientProvider client={queryClient}>
          <AuthProvider>
            <PrefsProvider>
              {/* Televize stavový řádek nemá; telefon ho ukazuje světlý nad tmavou aplikací. */}
              {isTV ? <StatusBar hidden /> : <StatusBar style="light" />}
              <Root />
            </PrefsProvider>
          </AuthProvider>
        </QueryClientProvider>
      </I18nextProvider>
    </SafeArea>
  )
}
