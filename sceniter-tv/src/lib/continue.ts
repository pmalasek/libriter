import { canResume, progressRatio, remainingLabel, t as tr, type ContinueItem } from 'sceniter-shared'
import { openMovie, openShow, play } from './nav'
import { episodeHero, episodeShort, movieHero, wideImage, type HeroInfo } from './titles'

/** Rozkoukaný titul z řady „Pokračovat ve sledování“ – sdílí ho Domů na TV i telefonu. */
export function continueHero(c: ContinueItem): HeroInfo | undefined {
  if (c.kind === 'movie' && c.movie) return movieHero(c.movie)
  if (c.episode) return episodeHero(c.episode, c.show)
  return undefined
}

export function playContinue(c: ContinueItem) {
  const start = !c.next && canResume(c.progress) ? c.progress.position_sec : 0
  if (c.kind === 'movie' && c.movie) {
    if (!c.movie.media_id) return openMovie(c.movie.id)
    play({ mediaId: c.movie.media_id, movieId: c.movie.id, title: c.movie.title, start })
  } else if (c.episode) {
    if (!c.episode.media_id) return openShow(c.episode.show_id)
    play({
      mediaId: c.episode.media_id,
      episodeId: c.episode.id,
      title: c.show?.title ?? c.episode.show_title ?? '',
      subtitle: episodeShort(c.episode),
      start,
    })
  }
}

/** Detail rozkoukaného titulu (film, nebo seriál dílu). */
export function openContinue(c: ContinueItem) {
  if (c.kind === 'movie' && c.movie) openMovie(c.movie.id)
  else if (c.episode) openShow(c.episode.show_id)
}

export const continueKey = (c: ContinueItem) => `${c.kind}${c.movie?.id ?? c.episode?.id}`

/** Karta: název, podtitul (díl, zbývá) a obrázek 16:9. */
export function continueCard(c: ContinueItem) {
  const isMovie = c.kind === 'movie'
  const ep = c.episode
  const duration = isMovie ? c.movie?.duration_sec : ep?.duration_sec
  return {
    title: isMovie ? c.movie?.title ?? '' : c.show?.title ?? ep?.show_title ?? '',
    subtitle: isMovie
      ? remainingLabel(c.progress, duration)
      : [ep ? episodeShort(ep) : '', c.next ? tr('video.home.nextEpisode') : remainingLabel(c.progress, duration)].filter(Boolean).join(' · '),
    image: isMovie
      ? wideImage(c.movie?.backdrop_path, c.movie?.updated_at)
      : wideImage(ep?.still_path, ep?.created_at) ?? wideImage(c.show?.backdrop_path, c.show?.updated_at),
    progress: c.next ? 0 : progressRatio(c.progress, duration),
  }
}
