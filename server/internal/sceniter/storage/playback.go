package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	corestorage "mediater/internal/core/storage"
)

// PlaybackContext popisuje přehrání, ke kterému patří zápis pozice. Hodnoty
// už prošly kontrolou v service (výčty, délky).
type PlaybackContext struct {
	PlayID        string
	Client        string
	ClientVersion string
	Mode          string
	Reason        string
	AudioIndex    *int
	// Zvuk, který klient dostal (z rozhodnutí o přehrávání).
	DeliveredCodec    string
	DeliveredChannels int
}

// legacyPlayID je ID přehrání za klienta, který ho neposílá: jedno přehrání
// na uživatele, soubor (nebo titul) a den.
func legacyPlayID(userID uuid.UUID, in ProgressInput) string {
	target := "-"
	switch {
	case in.MediaID != nil:
		target = in.MediaID.String()
	case in.MovieID != nil:
		target = in.MovieID.String()
	case in.EpisodeID != nil:
		target = in.EpisodeID.String()
	}
	return "legacy:" + userID.String() + ":" + target + ":" + in.RecordedAt.UTC().Format("2006-01-02")
}

// mediaOfTitle vrátí soubor jen tehdy, když opravdu patří k titulu.
func mediaOfTitle(ctx context.Context, q querier, mediaID, movieID, episodeID *uuid.UUID) (*uuid.UUID, error) {
	if mediaID == nil {
		return nil, nil
	}
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM sc_media_files
		WHERE id = ?1 AND ((?2 IS NOT NULL AND movie_id = ?2) OR (?3 IS NOT NULL AND episode_id = ?3))`,
		mediaID, movieID, episodeID).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("playback media: %w", err)
	}
	return mediaID, nil
}

// upsertPlayback založí přehrání, nebo posune jeho last_at. Vrací false, když
// ID přehrání patří jinému uživateli (pak se nic nezapisuje).
func upsertPlayback(ctx context.Context, q querier, userID uuid.UUID, playID string, media, movieID, episodeID *uuid.UUID,
	client, version string, at time.Time) (bool, error) {
	_, err := q.ExecContext(ctx, `
		INSERT INTO sc_playback (play_id, user_id, media_file_id, movie_id, episode_id, file_size, file_mtime,
		  client, client_version, started_at, last_at)
		VALUES (?1, ?2, ?3, ?4, ?5,
		  (SELECT size_bytes FROM sc_media_files WHERE id = ?3),
		  (SELECT mtime FROM sc_media_files WHERE id = ?3),
		  ?6, ?7, ?8, ?8)
		ON CONFLICT (play_id) DO UPDATE SET
		  last_at = MAX(last_at, excluded.last_at),
		  started_at = MIN(started_at, excluded.started_at),
		  client_version = COALESCE(excluded.client_version, client_version)
		WHERE sc_playback.user_id = excluded.user_id`,
		playID, userID, media, movieID, episodeID, client, nullStr(version), corestorage.SQLiteTime(at))
	if err != nil {
		if corestorage.IsForeignKeyViolation(err) {
			return false, ErrNotFound
		}
		return false, fmt.Errorf("playback: %w", err)
	}
	var owner uuid.UUID
	if err := q.QueryRowContext(ctx, `SELECT user_id FROM sc_playback WHERE play_id = ?1`, playID).Scan(&owner); err != nil {
		return false, fmt.Errorf("playback owner: %w", err)
	}
	return owner == userID, nil
}

// recordPlayback připíše odkoukané sekundy k přehrání. Volá se ve
// transakci SaveProgress, takže opakovaná událost nic nepřičte.
func recordPlayback(ctx context.Context, q querier, userID uuid.UUID, in ProgressInput, secs int) error {
	pc := in.Playback
	if pc == nil {
		// Starší klient bez kontextu: jen skutečně odkoukaný čas, ruční
		// „označit jako zhlédnuté“ (bez sekund) přehrání nezakládá.
		if secs == 0 {
			return nil
		}
		pc = &PlaybackContext{PlayID: legacyPlayID(userID, in), Client: "unknown", Mode: "unknown", Reason: "unknown"}
	}
	media, err := mediaOfTitle(ctx, q, in.MediaID, in.MovieID, in.EpisodeID)
	if err != nil {
		return err
	}
	ok, err := upsertPlayback(ctx, q, userID, pc.PlayID, media, in.MovieID, in.EpisodeID, pc.Client, pc.ClientVersion, in.RecordedAt)
	if err != nil || !ok || secs == 0 {
		return err
	}

	audio := -1
	var srcCodec sql.NullString
	var srcChannels sql.NullInt64
	if pc.AudioIndex != nil {
		audio = *pc.AudioIndex
		if media != nil {
			err := q.QueryRowContext(ctx, `SELECT codec, channels FROM sc_streams
				WHERE media_file_id = ?1 AND idx = ?2 AND kind = 'audio'`, media, audio).Scan(&srcCodec, &srcChannels)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("playback stream: %w", err)
			}
		}
	}
	var delivered any
	if pc.DeliveredChannels > 0 {
		delivered = pc.DeliveredChannels
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO sc_playback_seconds (play_id, day, mode, reason, audio_index, source_codec, source_channels,
		  delivered_codec, delivered_channels, seconds)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)
		ON CONFLICT (play_id, day, mode, reason, audio_index) DO UPDATE SET
		  seconds = seconds + excluded.seconds,
		  delivered_codec = COALESCE(excluded.delivered_codec, delivered_codec),
		  delivered_channels = COALESCE(excluded.delivered_channels, delivered_channels)`,
		pc.PlayID, in.RecordedAt.UTC().Format("2006-01-02"), pc.Mode, pc.Reason, audio, srcCodec, srcChannels,
		nullStr(pc.DeliveredCodec), delivered, secs)
	if err != nil {
		return fmt.Errorf("playback seconds: %w", err)
	}
	return nil
}

// PlaybackError je chyba přehrávače: přechod na dražší režim (escalate),
// nebo přehrání, které se nepodařilo (failed, busy).
type PlaybackError struct {
	PlayID        string
	MovieID       *uuid.UUID
	EpisodeID     *uuid.UUID
	MediaID       *uuid.UUID
	Client        string
	ClientVersion string
	Mode          string
	Code          string
	At            time.Time
}

// RecordPlaybackError zapíše chybu k přehrání (založí ho, pokud ještě není).
func (s *Store) RecordPlaybackError(ctx context.Context, userID uuid.UUID, e PlaybackError) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	media, err := mediaOfTitle(ctx, tx, e.MediaID, e.MovieID, e.EpisodeID)
	if err != nil {
		return err
	}
	ok, err := upsertPlayback(ctx, tx, userID, e.PlayID, media, e.MovieID, e.EpisodeID, e.Client, e.ClientVersion, e.At)
	if err != nil || !ok {
		return err
	}
	escalation := 0
	if e.Code == "escalate" {
		escalation = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sc_playback SET
		  escalations = escalations + ?2, failures = failures + (1 - ?2),
		  last_error = ?3, last_error_mode = ?4
		WHERE play_id = ?1`, e.PlayID, escalation, e.Code, nullStr(e.Mode)); err != nil {
		return fmt.Errorf("playback error: %w", err)
	}
	return tx.Commit()
}

// PlaybackModeSeconds jsou sekundy jednoho klienta v jednom režimu.
type PlaybackModeSeconds struct {
	Client  string
	Mode    string
	Reason  string
	Seconds int64
	// SurroundAvailable: sekundy souborů, které mají stopu s 5.1 a více.
	SurroundAvailable int64
	// SurroundDelivered: sekundy, kdy klient dostal 5.1 a více kanálů.
	SurroundDelivered int64
}

// PlaybackClientCounts jsou počty přehrání jednoho klienta.
type PlaybackClientCounts struct {
	Client        string
	Plays         int
	FailedStarts  int
	EscalatedPlay int
}

// PlaybackFileUsage je využití jednoho souboru (jen jeho současné verze).
type PlaybackFileUsage struct {
	MediaID          uuid.UUID
	FilePath         string
	MovieID          *uuid.UUID
	MovieTitle       *string
	MovieYear        *int
	ShowID           *uuid.UUID
	ShowTitle        *string
	Season           *int
	EpisodeID        *uuid.UUID
	Episode          *int
	Plays            int
	Seconds          int64
	TranscodeSeconds int64
	AudioSeconds     int64
	RemuxSeconds     int64
	Clients          []string
}

// PlaybackFilter omezuje statistiky na období a knihovnu.
type PlaybackFilter struct {
	Days      int
	LibraryID *uuid.UUID
}

func (f PlaybackFilter) sinceDay() string {
	return time.Now().UTC().AddDate(0, 0, -max(f.Days-1, 0)).Format("2006-01-02")
}

// playbackTitleJoin připojí titul přehrání kvůli filtru knihovny (?2).
const playbackTitleJoin = `
	LEFT JOIN sc_movies lm ON lm.id = p.movie_id
	LEFT JOIN sc_episodes le ON le.id = p.episode_id
	LEFT JOIN sc_seasons lse ON lse.id = le.season_id
	LEFT JOIN sc_shows lsh ON lsh.id = lse.show_id`

const playbackLibraryWhere = `(?2 IS NULL OR lm.library_id = ?2 OR lsh.library_id = ?2)`

// PlaybackModeStats vrátí sekundy po klientech, režimech a důvodech.
func (s *Store) PlaybackModeStats(ctx context.Context, f PlaybackFilter) ([]PlaybackModeSeconds, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.client, ps.mode, ps.reason, SUM(ps.seconds),
		  SUM(CASE WHEN EXISTS (SELECT 1 FROM sc_streams st WHERE st.media_file_id = p.media_file_id
		      AND st.kind = 'audio' AND st.channels >= 6) THEN ps.seconds ELSE 0 END),
		  SUM(CASE WHEN ps.delivered_channels >= 6 THEN ps.seconds ELSE 0 END)
		FROM sc_playback_seconds ps
		JOIN sc_playback p ON p.play_id = ps.play_id`+playbackTitleJoin+`
		WHERE ps.day >= ?1 AND `+playbackLibraryWhere+`
		GROUP BY p.client, ps.mode, ps.reason`, f.sinceDay(), f.LibraryID)
	if err != nil {
		return nil, fmt.Errorf("playback modes: %w", err)
	}
	defer rows.Close()
	out := []PlaybackModeSeconds{}
	for rows.Next() {
		var r PlaybackModeSeconds
		if err := rows.Scan(&r.Client, &r.Mode, &r.Reason, &r.Seconds, &r.SurroundAvailable, &r.SurroundDelivered); err != nil {
			return nil, fmt.Errorf("playback modes: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PlaybackClientStats vrátí počty přehrání po klientech. Přehrání se počítá,
// když v období přičetlo aspoň sekundu; nezdařený start je přehrání s chybou
// a bez jediné sekundy.
func (s *Store) PlaybackClientStats(ctx context.Context, f PlaybackFilter) ([]PlaybackClientCounts, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.client,
		  SUM(CASE WHEN COALESCE(t.secs, 0) > 0 THEN 1 ELSE 0 END),
		  SUM(CASE WHEN COALESCE(t.total, 0) = 0 AND p.failures > 0 THEN 1 ELSE 0 END),
		  SUM(CASE WHEN COALESCE(t.secs, 0) > 0 AND p.escalations > 0 THEN 1 ELSE 0 END)
		FROM sc_playback p
		LEFT JOIN (SELECT play_id, SUM(CASE WHEN day >= ?1 THEN seconds ELSE 0 END) AS secs, SUM(seconds) AS total
		           FROM sc_playback_seconds GROUP BY play_id) t ON t.play_id = p.play_id`+playbackTitleJoin+`
		WHERE p.last_at >= ?1 AND `+playbackLibraryWhere+`
		GROUP BY p.client`, f.sinceDay(), f.LibraryID)
	if err != nil {
		return nil, fmt.Errorf("playback clients: %w", err)
	}
	defer rows.Close()
	out := []PlaybackClientCounts{}
	for rows.Next() {
		var r PlaybackClientCounts
		if err := rows.Scan(&r.Client, &r.Plays, &r.FailedStarts, &r.EscalatedPlay); err != nil {
			return nil, fmt.Errorf("playback clients: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PlaybackFileStats vrátí soubory, které se v období přehrávaly přes server
// (přebalení, převod zvuku nebo obrazu), od nejdražších. Počítá se jen
// současná verze souboru (velikost a čas změny se shodují). limit <= 0 = vše.
func (s *Store) PlaybackFileStats(ctx context.Context, f PlaybackFilter, limit int) ([]PlaybackFileUsage, error) {
	if limit <= 0 {
		limit = -1
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT mf.id, mf.file_path, mf.movie_id, m.title, m.year, sh.id, sh.title, se.number, mf.episode_id, e.number,
		  COUNT(DISTINCT p.play_id), SUM(ps.seconds),
		  SUM(CASE WHEN ps.mode = 'transcode' THEN ps.seconds ELSE 0 END) AS tv,
		  SUM(CASE WHEN ps.mode = 'transcode_audio' THEN ps.seconds ELSE 0 END) AS ta,
		  SUM(CASE WHEN ps.mode = 'remux' THEN ps.seconds ELSE 0 END) AS rx,
		  GROUP_CONCAT(DISTINCT p.client)
		FROM sc_playback_seconds ps
		JOIN sc_playback p ON p.play_id = ps.play_id
		JOIN sc_media_files mf ON mf.id = p.media_file_id AND mf.size_bytes IS p.file_size AND mf.mtime IS p.file_mtime
		LEFT JOIN sc_movies m ON m.id = mf.movie_id
		LEFT JOIN sc_episodes e ON e.id = mf.episode_id
		LEFT JOIN sc_seasons se ON se.id = e.season_id
		LEFT JOIN sc_shows sh ON sh.id = se.show_id`+playbackTitleJoin+`
		WHERE ps.day >= ?1 AND `+playbackLibraryWhere+`
		GROUP BY mf.id
		HAVING tv + ta + rx > 0
		ORDER BY tv DESC, ta DESC, rx DESC
		LIMIT ?3`, f.sinceDay(), f.LibraryID, limit)
	if err != nil {
		return nil, fmt.Errorf("playback files: %w", err)
	}
	defer rows.Close()
	out := []PlaybackFileUsage{}
	for rows.Next() {
		var (
			r       PlaybackFileUsage
			clients sql.NullString
		)
		if err := rows.Scan(&r.MediaID, &r.FilePath, &r.MovieID, &r.MovieTitle, &r.MovieYear, &r.ShowID, &r.ShowTitle,
			&r.Season, &r.EpisodeID, &r.Episode, &r.Plays, &r.Seconds, &r.TranscodeSeconds, &r.AudioSeconds,
			&r.RemuxSeconds, &clients); err != nil {
			return nil, fmt.Errorf("playback files: %w", err)
		}
		if clients.Valid {
			r.Clients = strings.Split(clients.String, ",")
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
