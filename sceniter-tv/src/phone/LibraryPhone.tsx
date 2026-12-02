import { useCallback, useMemo, useRef, useState } from 'react'
import { FlatList, RefreshControl, StyleSheet, View, type ListRenderItem } from 'react-native'
import { router } from 'expo-router'
import { useTranslation } from 'react-i18next'
import { ArrowDownNarrowWideIcon, ArrowUpDownIcon, ArrowUpNarrowWideIcon, TagIcon } from 'lucide-react-native'
import type { Library } from 'sceniter-shared'
import { useGenres, useLibraries, useTitles } from '@/api/queries'
import { PosterCard } from '@/components/Cards'
import { GenrePicker } from '@/components/GenrePicker'
import { Sheet, SheetOption } from '@/components/Sheet'
import { SortPicker } from '@/components/SortPicker'
import { ErrorView, Loading } from '@/components/States'
import type { GridItem } from '@/components/LibraryGrid'
import { columnsFor, useLayout } from '@/lib/device'
import { openMovie, openShow } from '@/lib/nav'
import { pathOf } from '@/lib/navItems'
import { useLibrarySort } from '@/lib/prefs'
import { SORT_LABEL, type Sort } from '@/lib/sort'
import { posterImage } from '@/lib/titles'
import { ph, sp, TAB_BAR_HEIGHT } from '@/theme'
import { EmptyState } from './EmptyState'
import { PageHeader } from './Screen'
import { PButton, SelectField } from './ui'

const GAP = 12
/** Nejmenší šířka plakátu v mřížce – na výšku vyjdou tři sloupce. */
const MIN_POSTER = 100

/**
 * Výpis knihovny na telefonu (jako Knihy v Libriteru): nahoře přepínač
 * knihoven, skleněná hlavička s názvem, počtem, řazením a žánrem, pod ní
 * mřížka plakátů přes celou šířku. Počet sloupců podle šířky okna.
 */
export function LibraryPhone({ library }: { library: Library }) {
  const { t } = useTranslation()
  const { width, insets } = useLayout()
  const libraries = useLibraries().data ?? []
  const kind = library.kind
  const { sort, dir, setSort, setDir } = useLibrarySort(library.id)
  const [genre, setGenre] = useState('')
  const titles = useTitles(kind, { library: library.id, sort, dir, genre })
  const genres = useGenres(library.id).data ?? []
  const items = useMemo(() => titles.data?.pages.flatMap((p) => p.items) ?? [], [titles.data])
  const total = titles.data?.pages[0]?.total
  const [picker, setPicker] = useState<'sort' | 'genre' | 'library' | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const listRef = useRef<FlatList<GridItem>>(null)

  const available = width - insets.left - insets.right - sp.md * 2
  const columns = Math.max(3, columnsFor(available, MIN_POSTER, GAP))
  const posterW = Math.floor((available - GAP * (columns - 1)) / columns)

  const toTop = () => listRef.current?.scrollToOffset({ offset: 0, animated: false })
  const chooseSort = useCallback(
    (s: Sort) => {
      setSort(s)
      setPicker(null)
      toTop()
    },
    [setSort],
  )
  const chooseGenre = useCallback((g: string) => {
    setGenre(g)
    setPicker(null)
    toTop()
  }, [])
  const closePicker = useCallback(() => setPicker(null), [])

  const renderItem = useCallback<ListRenderItem<GridItem>>(
    ({ item }) => (
      <PosterCard
        width={posterW}
        title={item.title}
        subtitle={item.year ? String(item.year) : undefined}
        image={posterImage(item)}
        onPress={() => (kind === 'movie' ? openMovie(item.id) : openShow(item.id))}
      />
    ),
    [kind, posterW],
  )

  const header = (
    <View>
      <PageHeader
        panel
        eyebrow={t('video.nav.browse')}
        title={library.name}
        // Víc knihoven: název je přepínač (spodní panel) – čipy by na výšku utekly za okraj.
        onTitlePress={libraries.length > 1 ? () => setPicker('library') : undefined}
        description={total !== undefined ? t('video.browse.titles', { count: total }) : undefined}
      >
        <View style={styles.controls}>
          <SelectField grow icon={ArrowUpDownIcon} label={t(SORT_LABEL[sort])} onPress={() => setPicker('sort')} />
          <PButton
            size="icon"
            variant="outline"
            icon={dir === 'asc' ? ArrowDownNarrowWideIcon : ArrowUpNarrowWideIcon}
            accessibilityLabel={t(dir === 'asc' ? 'video.tv.sort.asc' : 'video.tv.sort.desc')}
            onPress={() => {
              setDir(dir === 'asc' ? 'desc' : 'asc')
              toTop()
            }}
          />
        </View>
        {genres.length > 0 || genre ? (
          <SelectField icon={TagIcon} label={genre || t('video.list.allGenres')} onPress={() => setPicker('genre')} />
        ) : null}
      </PageHeader>
    </View>
  )

  let body = null
  if (titles.isError && items.length === 0) body = <ErrorView onRetry={() => void titles.refetch()} />
  else if (!titles.data) body = <Loading />
  else if (items.length === 0)
    body = <EmptyState title={t(genre ? 'video.tv.genre.empty' : kind === 'movie' ? 'video.movies.empty' : 'video.shows.empty')} />

  return (
    <View style={[styles.root, { paddingTop: insets.top }]}>
      <FlatList
        ref={listRef}
        // Jiný počet sloupců (otočení) – FlatList ho za běhu změnit neumí.
        key={columns}
        data={body ? [] : items}
        numColumns={columns}
        keyExtractor={(x) => x.id}
        renderItem={renderItem}
        ListHeaderComponent={header}
        ListEmptyComponent={body ?? undefined}
        columnWrapperStyle={{ gap: GAP }}
        contentContainerStyle={{
          paddingTop: sp.md,
          paddingLeft: sp.md + insets.left,
          paddingRight: sp.md + insets.right,
          paddingBottom: TAB_BAR_HEIGHT + insets.bottom + sp.lg,
          gap: sp.md,
        }}
        style={titles.isPlaceholderData ? { opacity: 0.6 } : undefined}
        onEndReached={() => {
          if (titles.hasNextPage && !titles.isFetchingNextPage && !titles.isPlaceholderData) void titles.fetchNextPage()
        }}
        onEndReachedThreshold={1.5}
        initialNumToRender={columns * 4}
        keyboardDismissMode="on-drag"
        showsVerticalScrollIndicator={false}
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => {
              setRefreshing(true)
              void titles.refetch().finally(() => setRefreshing(false))
            }}
            tintColor={ph.primary}
            colors={[ph.primary]}
            progressBackgroundColor={ph.card}
          />
        }
      />
      {picker === 'sort' ? <SortPicker value={sort} onSelect={chooseSort} onClose={closePicker} /> : null}
      {picker === 'library' ? (
        <Sheet title={t('video.nav.browse')} onClose={closePicker}>
          {libraries.map((l) => (
            <SheetOption
              key={l.id}
              label={l.name}
              selected={l.id === library.id}
              onPress={() => {
                setPicker(null)
                if (l.id !== library.id) router.replace(pathOf(`lib:${l.id}`) as never)
              }}
            />
          ))}
        </Sheet>
      ) : null}
      {picker === 'genre' ? <GenrePicker genres={genres} value={genre} onSelect={chooseGenre} onClose={closePicker} /> : null}
    </View>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  controls: { flexDirection: 'row', gap: sp.sm },
})
