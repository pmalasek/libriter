import { memo, useCallback, useEffect, useRef, useState, type ReactElement } from 'react'
import { FlatList, StyleSheet, TVFocusGuideView, View } from 'react-native'
import { useTranslation } from 'react-i18next'
import { ChevronDownIcon, ChevronUpIcon } from 'lucide-react-native'
import { columnsFor, isTV, useLayout } from '@/lib/device'
import { Shelf } from '@/phone/Screen'
import { PButton } from '@/phone/ui'
import { card, px, safe, sp } from '@/theme'
import { CardWidth, PERSON_W } from './Cards'
import { T } from './T'

interface RowProps<T> {
  title?: string
  items: T[]
  keyOf: (item: T) => string
  render: (item: T, index: number) => ReactElement
  /** Šířka jedné položky (bez mezery) – pro getItemLayout. */
  itemWidth: number
  /** Levý okraj řady (domovská obrazovka nechává místo bočnímu menu). */
  inset?: number
  /** Telefon: odkaz „Zobrazit vše ›“ u nadpisu (vede na celý výpis). */
  onShowAll?: () => void
  /** Telefon na výšku: kolik řádků mřížky je vidět, než se rozbalí (Infinity = vše). */
  rows?: number
}

/**
 * Vodorovná řada karet. TVFocusGuideView s autoFocus vrací fokus na kartu,
 * ze které uživatel z řady odešel – pohyb nahoru/dolů nepřeskakuje sloupce.
 *
 * Android posouvá řadu za fokusem jen tak, aby karta byla celá uvnitř řady –
 * neví, že levý okraj překrývá boční menu. Řada proto posun srovná sama:
 * zaměřená karta nikdy nezačíná vlevo od `inset` (při pohybu doleva ani po
 * přeskládání dat, kdy by posun zůstal podle starého pořadí).
 */
function RowInner<T>(props: RowProps<T>) {
  return isTV ? <RowTV {...props} /> : <RowPhone {...props} />
}

/** Nejmenší šířka buňky mřížky telefonu podle druhu karty (z šířky v polici). */
function minCell(itemWidth: number): number {
  if (itemWidth >= card.wideW) return 150
  if (itemWidth <= PERSON_W) return 76
  return 100
}

/**
 * Telefon. Na šířku police jako v Libriteru (karty zaskakují, sahají ke
 * krajům). Na výšku by police ukázala dvě a půl karty a zbytek schovala
 * mimo displej – proto mřížka přes šířku obsahu: `rows` řádků, víc přes
 * „Zobrazit vše ›“ (onShowAll), jinak rozbalením na místě.
 * Rodič musí mít okraje obrazovky (Screen, detail).
 */
function RowPhone<T>({ title, items, keyOf, render, itemWidth, onShowAll, rows = 2 }: RowProps<T>) {
  const { t } = useTranslation()
  const { width, portrait, insets } = useLayout()
  const [open, setOpen] = useState(false)
  if (items.length === 0) return null
  if (!portrait) {
    return (
      <Shelf title={title} onShowAll={onShowAll} step={itemWidth + card.gap}>
        {items.map((x, i) => (
          <View key={keyOf(x)}>{render(x, i)}</View>
        ))}
      </Shelf>
    )
  }
  const available = width - insets.left - insets.right - sp.md * 2
  const columns = columnsFor(available, minCell(itemWidth), card.gap)
  const cell = Math.floor((available - card.gap * (columns - 1)) / columns)
  const limit = columns * rows
  const more = items.length > limit
  const shown = open || !more ? items : items.slice(0, limit)
  return (
    <Shelf title={title} onShowAll={more ? onShowAll : undefined} grid>
      <View style={styles.grid}>
        {shown.map((x, i) => (
          <View key={keyOf(x)} style={{ width: cell }}>
            <CardWidth.Provider value={cell}>{render(x, i)}</CardWidth.Provider>
          </View>
        ))}
      </View>
      {more && !onShowAll ? (
        <PButton
          variant="ghost"
          size="sm"
          icon={open ? ChevronUpIcon : ChevronDownIcon}
          label={t(open ? 'layout.expandableText.less' : 'layout.expandableText.more')}
          onPress={() => setOpen((o) => !o)}
          style={styles.more}
        />
      ) : null}
    </Shelf>
  )
}

function RowTV<T>({ title, items, keyOf, render, itemWidth, inset = safe.x }: RowProps<T>) {
  const listRef = useRef<FlatList<T>>(null)
  const scrollX = useRef(0)
  const focusedKey = useRef<string | null>(null)
  const step = itemWidth + card.gap

  // Karta i začíná v obsahu na inset + step·i; vidět od insetu = posun ≤ step·i.
  const align = useCallback(
    (index: number, animated: boolean) => {
      const max = step * index
      if (scrollX.current > max + 1) listRef.current?.scrollToOffset({ offset: max, animated })
    },
    [step],
  )

  // Data se přeskládala (obnova ze serveru) – zaměřená karta mohla změnit pozici.
  useEffect(() => {
    if (focusedKey.current === null) return
    const index = items.findIndex((x) => keyOf(x) === focusedKey.current)
    if (index >= 0) align(index, false)
    // keyOf bývá inline funkce – stačí reagovat na změnu dat.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [items, align])

  if (items.length === 0) return null
  return (
    <View style={styles.row}>
      {title ? (
        <T variant="section" style={[styles.title, { marginLeft: inset }]}>
          {title}
        </T>
      ) : null}
      <TVFocusGuideView autoFocus>
        <FlatList
          ref={listRef}
          horizontal
          data={items}
          keyExtractor={keyOf}
          renderItem={({ item, index }) => (
            // onFocus na TV probublává z karty – řada ví, co je zaměřené.
            <View
              onFocus={() => {
                focusedKey.current = keyOf(item)
                align(index, true)
              }}
            >
              {render(item, index)}
            </View>
          )}
          onScroll={(e) => (scrollX.current = e.nativeEvent.contentOffset.x)}
          scrollEventThrottle={32}
          showsHorizontalScrollIndicator={false}
          contentContainerStyle={[styles.content, { paddingLeft: inset }]}
          ItemSeparatorComponent={Separator}
          getItemLayout={(_, index) => ({ length: step, offset: inset + step * index, index })}
          initialNumToRender={8}
          windowSize={5}
          removeClippedSubviews
        />
      </TVFocusGuideView>
    </View>
  )
}

function Separator() {
  return <View style={{ width: card.gap }} />
}

export const Row = memo(RowInner) as typeof RowInner

const styles = StyleSheet.create({
  grid: { flexDirection: 'row', flexWrap: 'wrap', columnGap: card.gap, rowGap: sp.md },
  more: { alignSelf: 'center', marginTop: sp.sm },
  row: { marginBottom: px(44) },
  title: { marginBottom: px(18) },
  // Svislý okraj nechává místo pro zvětšenou kartu, ať ji FlatList neořízne.
  content: { paddingHorizontal: safe.x, paddingVertical: px(20) },
})
