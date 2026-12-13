// Typy API Sceniteru. Zrcadlí JSON modely server/internal/sceniter/model
// a odpovědi handlerů v server/internal/sceniter/handler.

import type { Role } from 'core-shared'

export type MatchState = 'unmatched' | 'auto' | 'manual' | 'ignored'
export type TitleKind = 'movie' | 'show'
export type ImageSource = '' | 'manual'
/** Druh obrázku titulu, který jde nahrát (PUT …/images/{image}). */
export type TitleImageKind = 'poster' | 'backdrop'
/** Ruční poměr stran titulu pro přehrávač (soubor bývá chybně označený). */
export type AspectRatio = '4:3' | '16:9'

/** Knihovna – podsložka VIDEO_ROOT s typem obsahu a zdrojem metadat. */
export interface Library {
  id: string
  dir: string
  name: string
  kind: TitleKind
  /** Jazyk metadat (ISO 639-1). */
  language: string
  /** Výchozí zdroj metadat (jméno pluginu). */
  provider?: string
  /** Ikona v menu (název z nabídky webu); chybí = podle typu. */
  icon?: string
  position: number
  enabled: boolean
  created_at: string
  updated_at: string
  /** Filmy nebo seriály se soubory. */
  item_count: number
  /** Obrázek knihovny na rozcestníku (jen ve výpisu povolených knihoven). */
  cover_path?: string
  cover_updated_at?: string
}

/** POST/PATCH /sceniter/admin/libraries – dir a kind jen při založení. */
export interface LibraryRequest {
  dir?: string
  name?: string
  kind?: TitleKind
  language?: string
  /** '' = bez automatického párování. */
  provider?: string
  /** '' = výchozí ikona podle typu. */
  icon?: string
  enabled?: boolean
}

/** Zdroj video metadat (plugin). */
export interface MetadataProvider {
  name: string
  title: string
  kinds: TitleKind[]
  languages: string[]
}

export type CreditRole = 'cast' | 'director' | 'writer' | 'creator'

/** Osoba z obsazení nebo štábu titulu. */
export interface Credit {
  person_id: string
  name: string
  role: CreditRole
  character?: string
  /** Fotka osoby (název v úložišti obrázků). */
  profile_path?: string
  updated_at?: string
}

/** Osoba (herec, režisér, scenárista, tvůrce). */
export interface Person {
  id: string
  name: string
  profile_path?: string
  updated_at: string
}

/** Položka filmografie: film nebo seriál z knihovny a role v něm. */
export interface PersonCredit {
  roles: CreditRole[]
  character?: string
  movie?: Movie
  show?: Show
}

export interface PersonDetail extends Person {
  credits: PersonCredit[]
}

export interface Movie {
  id: string
  library_id: string
  title: string
  original_title?: string
  year?: number
  overview?: string
  tagline?: string
  runtime_min?: number
  /** Zdroj (plugin) a ID titulu u něj; chybí u nespárovaného titulu. */
  meta_provider?: string
  meta_id?: string
  /** ID u ostatních databází: { imdb: 'tt…', tmdb: '603', csfd: '9499' }. */
  external_ids: Record<string, string>
  poster_path?: string
  backdrop_path?: string
  /** '' = obrázek ze zdroje metadat, 'manual' = nahrál editor (obnova metadat ho nepřepíše). */
  poster_source?: ImageSource
  backdrop_source?: ImageSource
  /** Hodnocení zdroje v procentech (0–100). */
  rating?: number
  /** Ruční poměr stran; chybí = podle souboru. */
  aspect_ratio?: AspectRatio
  /** Obsazení a štáb – jen v detailu, ve výpisech prázdné. */
  credits: Credit[]
  genres: string[]
  match_state: MatchState
  /** Kdy se automatické párování naposledy nepovedlo (žádný zdroj nenašel jistou shodu). */
  match_attempted_at?: string
  source_key: string
  created_at: string
  updated_at: string
  /** Čas změny nejnovějšího souboru (bez souborů = created_at); podle něj se řadí „Přidáno“. */
  latest_file_at: string
  /** Délka hlavního souboru (s). */
  duration_sec?: number
  /** Hlavní soubor filmu – ten se přehrává. */
  media_id?: string
  /** Největší rozměry obrazu ze souborů (štítek 4K). */
  video_width?: number
  video_height?: number
}

/**
 * Film ve stránkovaném výpisu – jen to, co potřebuje dlaždice nebo řádek.
 * Plný `Movie` mu vyhovuje taky.
 */
export type MovieSummary = Pick<
  Movie,
  | 'id'
  | 'library_id'
  | 'title'
  | 'original_title'
  | 'year'
  | 'poster_path'
  | 'backdrop_path'
  | 'rating'
  | 'match_state'
  | 'match_attempted_at'
  | 'source_key'
  | 'created_at'
  | 'updated_at'
  | 'latest_file_at'
  | 'duration_sec'
  | 'media_id'
>

export interface Show {
  id: string
  library_id: string
  title: string
  original_title?: string
  year?: number
  overview?: string
  status?: string
  meta_provider?: string
  meta_id?: string
  external_ids: Record<string, string>
  poster_path?: string
  backdrop_path?: string
  /** '' = obrázek ze zdroje metadat, 'manual' = nahrál editor (obnova metadat ho nepřepíše). */
  poster_source?: ImageSource
  backdrop_source?: ImageSource
  rating?: number
  /** Ruční poměr stran; chybí = podle souboru. */
  aspect_ratio?: AspectRatio
  /** Obsazení a štáb – jen v detailu, ve výpisech prázdné. */
  credits: Credit[]
  genres: string[]
  match_state: MatchState
  /** Kdy se automatické párování naposledy nepovedlo (žádný zdroj nenašel jistou shodu). */
  match_attempted_at?: string
  source_key: string
  created_at: string
  updated_at: string
  season_count: number
  episode_count: number
  /** Čas změny nejnovějšího souboru dílu (bez souborů = created_at); podle něj se řadí „Přidáno“. */
  latest_episode_at: string
  /** Největší rozměry obrazu přes soubory dílů (štítek 4K). */
  video_width?: number
  video_height?: number
}

/** Seriál ve stránkovaném výpisu. */
export type ShowSummary = Pick<
  Show,
  | 'id'
  | 'library_id'
  | 'title'
  | 'original_title'
  | 'year'
  | 'poster_path'
  | 'backdrop_path'
  | 'rating'
  | 'match_state'
  | 'match_attempted_at'
  | 'source_key'
  | 'created_at'
  | 'updated_at'
  | 'season_count'
  | 'episode_count'
  | 'latest_episode_at'
>

export interface Episode {
  id: string
  season_id: string
  show_id: string
  season: number
  number: number
  title?: string
  overview?: string
  air_date?: string
  still_path?: string
  runtime_min?: number
  created_at: string
  duration_sec?: number
  media_id?: string
  show_title?: string
  /** Pozadí seriálu – náhrada za chybějící obrázek dílu. */
  show_backdrop_path?: string
}

export interface WatchProgress {
  movie_id?: string
  episode_id?: string
  media_id?: string
  position_sec: number
  duration_sec?: number
  completed: boolean
  recorded_at: string
  updated_at: string
}

export interface EpisodeWithProgress extends Episode {
  progress?: WatchProgress
}

/** Řada s díly a jejich rozkoukaností (GET /sceniter/shows/{id}/seasons/{number}). */
export interface Season {
  id: string
  show_id: string
  number: number
  title?: string
  overview?: string
  poster_path?: string
  episodes: EpisodeWithProgress[]
}

/** Řada v detailu seriálu – bez dílů, ty se načítají po řadách. */
export interface SeasonInfo {
  id: string
  number: number
  title?: string
  poster_path?: string
  /** Díly se souborem a kolik z nich je dokoukaných. */
  episode_count: number
  watched_count: number
}

export interface Stream {
  index: number
  kind: 'video' | 'audio' | 'subtitle'
  codec?: string
  language?: string
  title?: string
  channels?: number
  is_default: boolean
  is_forced: boolean
  /** Komentář (režiséra apod.) a audiopopis; zvuk s nimi se sám nevybírá. */
  is_comment?: boolean
  is_visual_impaired?: boolean
}

export interface ExternalSubtitle {
  id: string
  language?: string
  format: string
  is_forced: boolean
}

export interface MediaFile {
  id: string
  movie_id?: string
  episode_id?: string
  file_path: string
  size_bytes: number
  container?: string
  duration_sec?: number
  bitrate?: number
  video_codec?: string
  video_profile?: string
  width?: number
  height?: number
  pix_fmt?: string
  probed_at?: string
  probe_error?: string
  streams: Stream[]
  external_subtitles: ExternalSubtitle[]
}

export interface UserState {
  in_watchlist: boolean
  rating?: number
  progress?: WatchProgress
}

export interface MovieDetail extends Movie {
  files: MediaFile[]
  /** Soubory přisloučené k filmu podle metadat, které lze oddělit. */
  detachable_files: string[]
  user: UserState
}

export interface ShowDetail extends Show {
  seasons: SeasonInfo[]
  user: UserState
  up_next?: EpisodeWithProgress
}

export interface EpisodeDetail {
  episode: Episode
  show: Show
  files: MediaFile[]
  progress?: WatchProgress | null
  next?: Episode | null
}

export interface ContinueItem {
  kind: 'movie' | 'episode'
  movie?: Movie
  episode?: Episode
  show?: Show
  progress?: WatchProgress
  /** Další díl, který uživatel ještě nezačal. */
  next: boolean
}

export interface WatchlistItem {
  kind: TitleKind
  movie?: Movie
  show?: Show
  added_at: string
}

/** Řádek domovské stránky za jednu knihovnu (nově přidané). */
export interface HomeLibrary {
  library: Library
  movies: Movie[]
  /** Seriály seřazené podle nejnovějšího přidaného dílu. */
  shows: Show[]
}

export interface Home {
  continue: ContinueItem[]
  libraries: HomeLibrary[]
  watchlist: WatchlistItem[]
}

export interface SearchResults {
  movies: Movie[]
  shows: Show[]
  people: Person[]
}

/** Průběh obnovy metadat spárovaných titulů (administrace). */
export type ShowIssueKind = 'duplicate_files' | 'gap' | 'positional'

/** Nález kontroly číslování dílů. */
export interface ShowIssueItem {
  kind: ShowIssueKind
  season: number
  /** Díl s více soubory (duplicate_files). */
  episode?: number
  /** Chybějící čísla dílů v řadě (gap). */
  missing?: number[]
  /** Dotčené soubory (duplicate_files; positional – všechny takové soubory řady). */
  files?: string[]
  /** ID souborů z files (duplicate_files) – pro přesun do koše. */
  file_ids?: string[]
  /** Velikosti souborů z files v bajtech (duplicate_files). */
  file_sizes?: number[]
  /** Složka dotčených souborů – odkaz na editor číslování. */
  dir?: string
}

/** Seriál s nálezy (GET /sceniter/admin/library/show-issues). */
export interface ShowIssue {
  id: string
  title: string
  source_key: string
  poster_path?: string
  updated_at: string
  issues: ShowIssueItem[]
}

/** Soubor filmu s více soubory; detachable = přisloučený podle metadat, lze oddělit. */
export interface MovieIssueFile {
  id: string
  file_path: string
  size_bytes: number
  detachable: boolean
}

/** Film s přisloučeným cizím souborem (GET /sceniter/admin/library/movie-issues). */
export interface MovieIssue {
  id: string
  title: string
  source_key: string
  poster_path?: string
  updated_at: string
  files: MovieIssueFile[]
}

/** Soubor dílu v editoru číslování složky. */
export interface ShowFolderFile {
  id: string
  file_path: string
  name: string
  season: number
  episode: number
  /** Číslo dílu nese název souboru; jinak ho určilo pořadí ve složce. */
  from_name: boolean
}

/** Složka seriálu se soubory dílů (GET /sceniter/shows/{id}/folders). */
export interface ShowFolder {
  dir: string
  /** Řada podle názvu složky, jinak řada většiny souborů. */
  season: number
  files: ShowFolderFile[]
}

export interface RenumberSubtitle {
  old_path: string
  new_path: string
}

/** Jeden soubor plánu přečíslování; new_path === old_path, když název už číslo nese. */
export interface RenumberChange {
  media_id: string
  old_path: string
  new_path: string
  season: number
  episode: number
  subtitles: RenumberSubtitle[]
}

/** Výsledek (nebo náhled) přečíslování složky (POST /sceniter/shows/{id}/renumber). */
export interface RenumberPlan {
  season: number
  files: RenumberChange[]
}

/** Video v koši knihovny. */
export interface TrashItem {
  /** Cesta v koši relativní k VIDEO_ROOT. */
  path: string
  /** Kam se soubor obnoví. */
  original_path: string
  size_bytes: number
  trashed_at: string
  subtitles: string[]
}

/** Koš jedné knihovny (GET /sceniter/admin/trash). */
export interface TrashLibrary {
  dir: string
  name: string
  /** Všechny soubory v koši včetně titulků. */
  size_bytes: number
  items: TrashItem[]
}

export interface RefreshStatus {
  running: boolean
  done: number
  total: number
  failed: number
}

/** Průběh automatického párování nespárovaných titulů (administrace). */
export interface MatchStatus {
  running: boolean
  done: number
  total: number
  matched: number
  failed: number
  /** Odložené – zdroj odmítal požadavky, dopárují se po pauze. */
  deferred: number
  /** Titul, který se právě páruje. */
  current?: string
  /** Konec pauzy zdroje, po kterém párování pokračuje. */
  paused_until?: string
}

export type PlaybackMode = 'direct' | 'remux' | 'transcode_audio' | 'transcode'

export interface SubtitleTrack {
  key: string
  url: string
  language?: string
  title?: string
  forced: boolean
  external: boolean
  default: boolean
}

/** GET /sceniter/media/{id}/playback – adresy už nesou token (?t=). */
export interface Playback {
  media_id: string
  url: string
  hls: boolean
  duration_sec?: number
  token_expires_at: string
  mode: PlaybackMode
  reasons: string[]
  audio_index?: number
  audio: Stream[]
  subtitles: SubtitleTrack[]
  unsupported_subtitles: number[]
  transcoding_available: boolean
  /** Ruční poměr stran titulu; chybí = podle souboru. */
  aspect_ratio?: AspectRatio
  /** Zvuk, který přehrávač v tomto režimu dostane (pro statistiky). */
  audio_out?: AudioFormat
}

export interface AudioFormat {
  codec: string
  channels?: number
}

/**
 * Na čem se přehrává – pro statistiky. Nezaměňovat s profilem kodeků
 * (telefon s Androidem má profil „androidtv“, klient „android“).
 */
export type PlaybackClient =
  | 'google_tv'
  | 'android'
  | 'apple_tv'
  | 'ios'
  | 'web_chrome'
  | 'web_edge'
  | 'web_firefox'
  | 'web_safari'
  | 'web_other'

/** Proč přehrávač hraje v daném režimu: rozhodl server, nebo přešel po chybě. */
/** Proč běží režim / stopa: rozhodnutí serveru, eskalace po chybě, náhradní stereo stopa po chybě. */
export type PlaybackModeReason = 'server' | 'client_error' | 'audio_fallback'

/** Kontext přehrání, který se posílá se zápisem pozice. */
export interface PlaybackContext {
  /** ID jednoho spuštění titulu (UUID). */
  play_id: string
  client: PlaybackClient
  client_version?: string
  mode: PlaybackMode
  mode_reason: PlaybackModeReason
  audio_index?: number
  audio_out?: AudioFormat
}

/** POST /sceniter/playback/error */
export interface PlaybackErrorRequest {
  play_id: string
  movie_id?: string
  episode_id?: string
  media_id?: string
  client: PlaybackClient
  client_version?: string
  mode: PlaybackMode
  /** escalate = přechod na dražší režim, failed = přehrání se nepodařilo, busy = plný server. */
  code: 'escalate' | 'failed' | 'busy'
}

/** PUT /sceniter/progress */
export interface ProgressRequest {
  movie_id?: string
  episode_id?: string
  media_id?: string
  position_sec: number
  duration_sec?: number
  watched_seconds?: number
  completed?: boolean
  device_id?: string
  recorded_at?: string
  /** Kontext přehrání pro statistiky (play_id, klient, režim, zvuk). */
  play_id?: string
  client?: PlaybackClient
  client_version?: string
  mode?: PlaybackMode
  mode_reason?: PlaybackModeReason
  audio_index?: number
  audio_out?: AudioFormat
}

export interface SceniterConfig {
  enabled: boolean
  metadata_providers: MetadataProvider[]
  transcoding: boolean
  profiles: string[]
}

// --- administrace ---

export interface SceniterScannerStatus {
  running: boolean
  trigger: string
  started_at: string | null
  finished_at: string | null
  processed: number
  added: number
  removed: number
  errors: number
  last_error: string
  watcher_active: boolean
  ffprobe: boolean
  /** Znovuprozkoumání souborů se staršími údaji z ffprobe. */
  reprobe: SceniterReprobeStatus
}

/** Průběh znovuprozkoumání souborů se staršími údaji z ffprobe. */
export interface SceniterReprobeStatus {
  running: boolean
  total: number
  done: number
  failed: number
  cancelled: boolean
  started_at?: string
  finished_at?: string
}

export interface ResourceSample {
  at: number // Unix ms
  cpu_percent?: number
  memory_bytes?: number
  rx_bytes_sec?: number
  tx_bytes_sec?: number
}

export type ResourcePeriod = 'live' | 'today' | 'week' | 'month' | 'year'

export interface ResourceHistory {
  from: number
  to: number
  step: number // ms
  scope: 'host' | 'container' | 'unavailable'
  memory_total?: number
  samples: ResourceSample[]
}

export interface SceniterStats {
  library: {
    movies: number
    shows: number
    episodes: number
    files: number
    total_bytes: number
    unmatched_movies: number
    unmatched_shows: number
    /** Nespárované tituly, pro které žádný zdroj nenašel jistou shodu. */
    failed_movies: number
    failed_shows: number
  }
  scanner: SceniterScannerStatus
  transcodes: number
  /** Je nainstalovaný aspoň jeden zdroj video metadat. */
  metadata: boolean
}

// ---- statistiky přehrávání (GET /sceniter/admin/playback-stats) ----

/** Sekundy po režimech přehrávání. */
export interface PlaybackModeSeconds {
  direct: number
  remux: number
  transcode_audio: number
  transcode: number
  unknown: number
}

/** Souhrn jednoho klienta (client „all“ = všichni, „unknown“ = starší klienti). */
export interface PlaybackClientStats {
  client: PlaybackClient | 'all' | 'unknown'
  plays: number
  seconds: number
  modes: PlaybackModeSeconds
  /** Sekundy v režimu, který přehrávač vyžádal po chybě. */
  after_error_seconds: number
  failed_starts: number
  escalated_plays: number
  /** Sekundy souborů se zvukem 5.1 a z nich sekundy, kdy klient 5.1 dostal. */
  surround_available_seconds: number
  surround_delivered_seconds: number
}

/** Soubor, který server při přehrávání přebaloval nebo převáděl. */
export interface PlaybackFile {
  media_id: string
  file_path: string
  kind: 'movie' | 'episode'
  movie_id?: string
  show_id?: string
  episode_id?: string
  title: string
  year?: number
  season?: number
  episode?: number
  plays: number
  seconds: number
  transcode_seconds: number
  transcode_audio_seconds: number
  remux_seconds: number
  clients: string[]
}

export interface PlaybackStats {
  days: number
  total: PlaybackClientStats
  clients: PlaybackClientStats[]
  files: PlaybackFile[]
}

// ---- optimalizace knihovny (GET /sceniter/admin/optimization) ----

export type OptimizeGoal = 'compatibility' | 'space' | 'both'
export type OptimizeAction = 'none' | 'convert' | 'optional' | 'review'
export type OptimizePriority = 'transcode' | 'audio' | 'remux' | 'space' | ''

/** Cíl převodu: rozměry, kvalita x264 a datový tok nového sterea. */
export interface OptimizeProfile {
  goal: OptimizeGoal
  max_width: number
  max_height: number
  crf: number
  preset: string
  stereo_bitrate: number
}

export interface OptimizeAudioPlan {
  source: number
  op: 'copy' | 'aac' | 'ac3'
  codec: string
  channels: number
  bitrate?: number
  language?: string
  title?: string
  default: boolean
  comment?: boolean
  visual_impaired?: boolean
  added?: boolean
}

export interface OptimizeSubtitlePlan {
  source?: number
  external?: string
  /** mov_text = vložit do MP4, extract = ASS vedle videa, extract_sup = PGS vedle videa (.sup). */
  op: 'mov_text' | 'extract' | 'extract_sup'
  language?: string
  title?: string
  forced: boolean
  default: boolean
}

export interface OptimizePlan {
  action: OptimizeAction
  priority: OptimizePriority
  reasons: string[]
  lossy: string[]
  container: string
  video: {
    op: 'copy' | 'encode'
    source: number
    width: number
    height: number
    deinterlace?: boolean
    /** Přenosová funkce HDR zdroje – převod ho tone mappingem převede na SDR. */
    tone_map?: string
  }
  audio: OptimizeAudioPlan[]
  subtitles: OptimizeSubtitlePlan[]
  /** Režim přehrávání podle klienta před převodem a po něm (web, safari, tvos, androidtv, androidtv_surround). */
  before: Record<string, PlaybackMode>
  after: Record<string, PlaybackMode>
  incomplete: boolean
  added_bytes?: number
}

export interface OptimizeTrack {
  index?: number
  codec: string
  channels?: number
  language?: string
  comment?: boolean
  external?: boolean
}

export interface OptimizeItem {
  media_id: string
  kind: 'movie' | 'episode'
  movie_id?: string
  show_id?: string
  episode_id?: string
  title: string
  year?: number
  season?: number
  episode?: number
  library_id: string
  library_name: string
  file_path: string
  size_bytes: number
  duration_sec?: number
  container?: string
  video_codec?: string
  width?: number
  height?: number
  audio: OptimizeTrack[]
  subtitles: OptimizeTrack[]
  surround: boolean
  plan: OptimizePlan
  /** Plán „Převést i tak“ u souboru k ruční kontrole (se souhlasem se ztrátou). */
  force_plan?: OptimizePlan
  profile: OptimizeProfile
  usage: {
    plays: number
    seconds: number
    transcode_seconds: number
    transcode_audio_seconds: number
    remux_seconds: number
  }
  version: string
  /** Priorita převodu (přínos / cena) s rozpadem. */
  score: OptimizeScore
  /** Rozpracovaná úloha převodu souboru. */
}

/** Důvody, které zvedly skóre převodu. */
export type OptimizeScoreFactor = 'history' | 'in_progress' | 'watchlist' | 'recent' | 'clients' | 'space'

/**
 * Priorita převodu: přínos (vážené sekundy živého převodu, které převod
 * ušetří) děleno cenou (odhad doby převodu v sekundách) × 1000.
 */
export interface OptimizeScore {
  value: number
  benefit: number
  cost: number
  factors: OptimizeScoreFactor[]
}

export interface OptimizeCounts {
  total: number
  action: Partial<Record<OptimizeAction, number>>
  priority: Partial<Record<Exclude<OptimizePriority, ''>, number>>
  transcode_seconds: number
  transcode_audio_seconds: number
  remux_seconds: number
  size_bytes: number
}

export interface OptimizeList {
  items: OptimizeItem[]
  total: number
  page: number
  per_page: number
  counts: OptimizeCounts
  usage_days: number
  clients: string[]
  incomplete: number
  /** Soubory odpovídající filtru, které už jsou ve frontě (v seznamu nejsou). */
  queued: number
}

/** Filtry seznamu Optimalizace (prázdné = bez omezení). */
export interface OptimizeFilters {
  goal?: OptimizeGoal
  library?: string
  show?: string
  kind?: 'movie' | 'episode'
  action?: 'todo' | OptimizeAction | 'all'
  operation?: 'encode' | 'remux' | 'audio' | 'subtitles'
  codec?: string
  min_height?: number
  max_height?: number
  surround?: boolean
  client?: string
  priority?: Exclude<OptimizePriority, ''>
  q?: string
}

/** Seriál se součty doporučení dílů (GET /admin/optimization/shows). */
export interface OptimizeShow {
  show_id: string
  title: string
  library_name: string
  files: number
  /** Díly k převodu bez rozpracované úlohy. */
  to_convert: number
  queued: number
  size_bytes: number
  score: number
  transcode_seconds: number
}

export interface OptimizeShowList {
  items: OptimizeShow[]
  total: number
  page: number
  per_page: number
}

export interface OptimizeProfileOverride {
  kind: 'movie' | 'episode'
  library_id?: string
  show_id?: string
  profile: OptimizeProfile
}

export interface OptimizeProfiles {
  defaults: Record<'movie' | 'episode', OptimizeProfile>
  overrides: OptimizeProfileOverride[]
}

// ---- fronta převodů (GET /sceniter/admin/optimization/jobs) ----

export type OptimizeJobState =
  | 'queued'
  | 'running'
  | 'verifying'
  | 'ready'
  | 'swapping'
  | 'done'
  | 'restoring'
  | 'restored'
  | 'paused'
  | 'error'
  | 'cancelled'

export type OptimizeJobAction = 'pause' | 'resume' | 'cancel' | 'retry' | 'restore' | 'delete_original' | 'force'

export interface OptimizeJob {
  id: string
  media_id?: string
  kind: 'movie' | 'episode'
  title: string
  source_path: string
  source_size: number
  /** Ve výpisu fronty chybí (lehký výpis). */
  profile?: OptimizeProfile
  plan?: OptimizePlan
  state: OptimizeJobState
  /** Spuštěno ručně: převede se i mimo okno a při vypnuté frontě. */
  forced: boolean
  /** Priorita (přínos / cena); fronta bere vynucené, pak podle skóre. */
  score: number
  /** Odhad doby převodu v sekundách. */
  est_seconds: number
  /** 0–1 */
  progress: number
  /** Násobek rychlosti přehrávání. */
  speed?: number
  eta_seconds?: number
  target_path?: string
  backup_path?: string
  result_size?: number
  backup_size?: number
  error?: string
  created_at: string
  started_at?: string
  finished_at?: string
  updated_at: string
}

/** Proč fronta stojí: vypnutá, mimo okno, živý převod, zátěž, chybí ffmpeg. */
export type OptimizeHold = '' | 'disabled' | 'window' | 'live' | 'load' | 'no_ffmpeg'

export interface OptimizeJobs {
  jobs: OptimizeJob[]
  total: number
  page: number
  per_page: number
  status: {
    enabled: boolean
    /** Okna podle dne v týdnu, od pondělí (7 položek). */
    days: OptimizeDayWindow[]
    hold: OptimizeHold
    current?: string
    suspended: boolean
    /** Úlohy připravené k výměně, jejichž soubor se právě přehrává. */
    waiting_play: string[]
    /** Poslední hromadná akce. */
    bulk?: OptimizeBulkStatus
  }
  counts: Partial<Record<OptimizeJobState, number>>
  summary: {
    /** Úlohy, které převod ještě čeká (fronta, běžící, pozastavené). */
    pending: number
    remaining_seconds: number
    /** Kdy podle rozvrhu fronta skončí (chybí = kdykoli, nebo žádný den). */
    finish_at?: string
    /** Rozvrh nemá žádný den k převodu. */
    no_days?: boolean
    source_size: number
    /** Rychlosti v odhadu (násobek přehrávání); measured = změřené. */
    speeds: { encode: number; copy: number; measured: boolean }
  }
  /** Dokončené úlohy, které smaže „Vyčistit dokončené“. */
  clearable: number
}

/** Hromadná akce nad úlohami fronty (POST /admin/optimization/jobs/bulk). */
export type OptimizeBulkAction = OptimizeJobAction

export interface OptimizeBulkRequest {
  action: OptimizeBulkAction
  job_ids?: string[]
  /** Místo výčtu: všechny úlohy podle filtru (originals = pohled Originály). */
  filter?: { state?: string; q?: string; originals?: boolean }
}

/** Průběh hromadné akce; poslední zůstává vidět do začátku další. */
export interface OptimizeBulkStatus {
  action: OptimizeBulkAction | string
  total: number
  done: number
  /** Úloha mezitím změnila stav a akce u ní nešla. */
  skipped: number
  failed: number
  /** Prvních 20 chyb. */
  errors: { job_id: string; title: string; error: string }[]
  running: boolean
  cancelled: boolean
  started_at: string
  finished_at?: string
}

/** Filtr výpisu fronty. */
export interface OptimizeJobsQuery {
  state?: OptimizeJobState[]
  q?: string
  page?: number
}

/** Rozvrh fronty z administrace (PUT /admin/optimization/settings). */
export interface OptimizeQueueSettings {
  enabled: boolean
  /** Sedm dní od pondělí. */
  days: OptimizeDayWindow[]
}

/**
 * Okno převodů jednoho dne: "HH:MM", místní čas serveru. Stejné od i do =
 * celý den; konec před začátkem = přes půlnoc (patří ke dni začátku).
 */
export interface OptimizeDayWindow {
  on: boolean
  start: string
  end: string
}

export interface OptimizeEnqueueResult {
  queued: number
  skipped: Partial<Record<'not_needed' | 'review' | 'queued' | 'read_only', number>>
}

export interface OptimizeOriginal {
  job_id: string
  media_id?: string
  title: string
  path: string
  source_path: string
  target_path: string
  size: number
  result_size: number
  finished_at?: string
}

export interface OptimizeOriginals {
  items: OptimizeOriginal[]
  total: number
  page: number
  per_page: number
  /** Součty za celý filtr, ne jen stránku. */
  total_size: number
  result_size: number
  disks: { library_id: string; name: string; free: number; total: number }[]
  /** Poslední hromadná akce (průběh obnovy či mazání). */
  bulk?: OptimizeBulkStatus
}

// ---- statistika sledování (GET /sceniter/admin/watching) ----

/**
 * Řádek přehledu sledování – jeden účet a součty jeho historie. Titulem se
 * rozumí film nebo seriál; účet bez historie má nuly a last_watched_at chybí.
 */
export interface WatchingSummary {
  user_id: string
  display_name: string
  email: string
  role: Role
  seconds_watched: number
  movies: number
  shows: number
  episodes: number
  last_watched_at?: string
}

/**
 * Řádek historie: titul a den (UTC). U filmu jsou vyplněná pole movie_*,
 * u dílu show_*, season, episode*.
 */
export interface WatchHistoryEntry {
  day: string
  kind: 'movie' | 'episode'
  movie_id?: string
  movie_title?: string
  movie_year?: number
  show_id?: string
  show_title?: string
  season?: number
  episode_id?: string
  episode?: number
  episode_title?: string
  seconds: number
  first_at: string
  last_at: string
}

/** GET /sceniter/admin/watching/{userId}?days= */
export interface WatchingDetail {
  user: { id: string; display_name: string; email: string; role: Role }
  days: number
  entries: WatchHistoryEntry[]
}

/** Výsledek hledání u zdroje metadat (pro ruční párování). */
export interface MetadataResult {
  id: string
  url?: string
  title: string
  original_title?: string
  year?: number
  note?: string
  image_url?: string
}

export interface MetadataSearchResponse {
  provider: string
  results: MetadataResult[]
}

export interface TranscodeSession {
  id: string
  user_id: string
  media_id: string
  mode: PlaybackMode
  /** Výstup zvuku: kopie, AAC stereo, nebo AC3 5.1 (chybí u staršího serveru). */
  audio_out?: 'copy' | 'aac' | 'ac3'
  source?: {
    container?: string
    video_codec?: string
    width?: number
    height?: number
    audio?: Stream
    no_audio?: boolean
  }
  target_height?: number
  started_at: string
  last_access: string
  running: boolean
  error?: string
  /** Kdo převádí; chybí, když se účet nepodařilo dohledat. */
  user?: { id: string; display_name: string; email: string; role: string }
  /** Co se převádí: film, nebo díl seriálu; chybí u smazaného souboru. */
  title?: {
    movie_id?: string
    movie_title?: string
    movie_year?: number
    show_id?: string
    show_title?: string
    season?: number
    episode_id?: string
    episode?: number
    episode_title?: string
  }
}

export interface TitlePatch {
  title?: string
  original_title?: string
  year?: number
  overview?: string
}
