import { useEffect, useState } from 'react'
import { Pressable, StyleSheet, TextInput, View } from 'react-native'
import { useTranslation } from 'react-i18next'
import { SearchIcon, XIcon } from 'lucide-react-native'
import { profileUrl, type Movie, type Person, type Show } from 'sceniter-shared'
import { useSearch } from '@/api/queries'
import { PERSON_W, PersonCard, PosterCard } from '@/components/Cards'
import { Row } from '@/components/Row'
import { openMovie, openPerson, openShow } from '@/lib/nav'
import { posterImage } from '@/lib/titles'
import { card, fonts, ph, pr, sp } from '@/theme'
import { EmptyState } from './EmptyState'
import { PageHeader, Screen } from './Screen'

/**
 * Hledání na telefonu: hlavička s polem (jako SearchInput v Libriteru),
 * výsledky jako police – filmy, seriály, osoby.
 */
export function SearchPhone() {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => setQuery(text.trim()), 300)
    return () => clearTimeout(timer)
  }, [text])
  const results = useSearch(query)
  const r = results.data
  const nothing = query.length > 1 && r && r.movies.length + r.shows.length + r.people.length === 0

  return (
    <Screen tabs>
      <PageHeader title={t('video.search.title')}>
        <View style={styles.field}>
          <SearchIcon size={16} color={ph.mutedForeground} />
          <TextInput
            value={text}
            onChangeText={setText}
            placeholder={t('video.search.placeholder')}
            placeholderTextColor={ph.mutedForeground}
            autoCorrect={false}
            autoCapitalize="none"
            returnKeyType="search"
            selectionColor={ph.primary}
            style={styles.input}
          />
          {text ? (
            <Pressable onPress={() => setText('')} hitSlop={10} accessibilityRole="button" accessibilityLabel={t('common.close')}>
              <XIcon size={16} color={ph.mutedForeground} />
            </Pressable>
          ) : null}
        </View>
      </PageHeader>

      {query.length < 2 ? (
        <EmptyState icon={SearchIcon} title={t('video.search.title')} description={t('video.search.empty')} />
      ) : nothing ? (
        <EmptyState icon={SearchIcon} title={t('video.search.noResults', { query })} />
      ) : null}

      <Row<Movie>
        title={t('video.movies.title')}
        items={r?.movies ?? []}
        itemWidth={card.posterW}
        rows={Infinity}
        keyOf={(m) => m.id}
        render={(m) => <PosterCard title={m.title} subtitle={m.year ? String(m.year) : undefined} image={posterImage(m)} onPress={() => openMovie(m.id)} />}
      />
      <Row<Show>
        title={t('video.shows.title')}
        items={r?.shows ?? []}
        itemWidth={card.posterW}
        rows={Infinity}
        keyOf={(s) => s.id}
        render={(s) => <PosterCard title={s.title} subtitle={s.year ? String(s.year) : undefined} image={posterImage(s)} onPress={() => openShow(s.id)} />}
      />
      <Row<Person>
        title={t('video.search.people')}
        items={r?.people ?? []}
        itemWidth={PERSON_W}
        rows={Infinity}
        keyOf={(p) => p.id}
        render={(p) => <PersonCard title={p.name} image={profileUrl(p, 200)} onPress={() => openPerson(p.id)} />}
      />
    </Screen>
  )
}

const styles = StyleSheet.create({
  field: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: sp.sm,
    height: 44,
    paddingHorizontal: 12,
    borderRadius: pr.lg,
    borderWidth: 1,
    borderColor: ph.border,
    backgroundColor: ph.card,
  },
  input: { flex: 1, height: '100%', color: ph.foreground, fontFamily: fonts.body, fontSize: 15, paddingVertical: 0 },
})
