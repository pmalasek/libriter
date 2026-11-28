import type { ComponentProps, ComponentType, Ref } from 'react'
import { TVFocusGuideView, useTVEventHandler, type HostInstance, type TVRemoteEvent } from 'react-native'

// Typy pro TV, které generované typy react-native-tvos (od 0.87 jediné
// veřejné – „strict TypeScript API“) nepopisují tak, jak se knihovna za běhu
// chová. Až je fork doplní, tenhle soubor se dá zúžit na pouhé re-exporty.

/**
 * Instance nativního View. `requestTVFocus` na ni přidává komponenta View
 * forku (viz Libraries/Components/View/View.js), v typu HostInstance ale chybí.
 */
export type TVView = HostInstance & { requestTVFocus(): void }

/**
 * Událost ovladače. `eventKeyAction` je na Androidu číslo z KeyEvent
 * (0 = stisk, 1 = uvolnění, -1 = neznámé), generovaný typ tvrdí string.
 */
export type TVEvent = Omit<TVRemoteEvent, 'eventKeyAction'> & { eventKeyAction?: number }

export function useTVEvents(handler: (event: TVEvent) => void) {
  useTVEventHandler(handler as unknown as (event: TVRemoteEvent) => void)
}

/** Ref na TVView pro komponenty, jejichž typ čeká holou HostInstance. */
export function hostRef(ref: Ref<TVView> | undefined) {
  return ref as Ref<HostInstance> | undefined
}

/** TVFocusGuideView ref přijímá (předává ho svému View), typ ho ale neuvádí. */
export const FocusGuide = TVFocusGuideView as ComponentType<
  ComponentProps<typeof TVFocusGuideView> & { ref?: Ref<TVView> }
>
