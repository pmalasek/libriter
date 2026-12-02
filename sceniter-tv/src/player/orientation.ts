import { useEffect } from 'react'
import { isTV } from '@/lib/device'

/**
 * Přehrávač na telefonu: po dobu přehrávání na šířku (obě strany podle
 * senzoru), po odchodu zase volné otáčení. Modul se načte až tady a jen
 * mimo televizi – na tvOS nativní část není (podspec jen pro iOS).
 */
export function useLandscapeWhilePlaying() {
  useEffect(() => {
    if (isTV) return
    // eslint-disable-next-line @typescript-eslint/no-require-imports
    const SO = require('expo-screen-orientation') as typeof import('expo-screen-orientation')
    void SO.lockAsync(SO.OrientationLock.LANDSCAPE).catch(() => {})
    return () => {
      void SO.unlockAsync().catch(() => {})
    }
  }, [])
}
