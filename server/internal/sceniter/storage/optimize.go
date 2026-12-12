package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"

	corestorage "mediater/internal/core/storage"
	"mediater/internal/sceniter/model"
)

// OptimizeMedia je soubor s titulem a knihovnou pro analýzu optimalizace.
type OptimizeMedia struct {
	model.MediaFile
	Kind            string // movie | episode
	LibraryID       uuid.UUID
	LibraryName     string
	LibraryLanguage string
	Title           string
	Year            *int
	ShowID          *uuid.UUID
	Season          *int
	Episode         *int
}

// OptimizeFilter omezí načtené soubory (nil = vše).
type OptimizeFilter struct {
	LibraryID *uuid.UUID
	ShowID    *uuid.UUID
	MediaIDs  []uuid.UUID
}

// ListOptimizeMedia načte soubory knihovny se stopami a externími titulky
// ve třech dotazech (bez čtení souborů z disku).
func (s *Store) ListOptimizeMedia(ctx context.Context, f OptimizeFilter) ([]OptimizeMedia, error) {
	where := `WHERE (?1 IS NULL OR l.id = ?1) AND (?2 IS NULL OR sh.id = ?2)`
	args := []any{f.LibraryID, f.ShowID}
	if f.MediaIDs != nil {
		if len(f.MediaIDs) == 0 {
			return []OptimizeMedia{}, nil
		}
		where += ` AND mf.id IN (SELECT value FROM json_each(?3))`
		ids := make([]string, len(f.MediaIDs))
		for i, id := range f.MediaIDs {
			ids[i] = `"` + id.String() + `"`
		}
		args = append(args, "["+strings.Join(ids, ",")+"]")
	}
	const joins = `
		LEFT JOIN sc_movies m ON m.id = mf.movie_id
		LEFT JOIN sc_episodes e ON e.id = mf.episode_id
		LEFT JOIN sc_seasons se ON se.id = e.season_id
		LEFT JOIN sc_shows sh ON sh.id = se.show_id
		JOIN sc_libraries l ON l.id = COALESCE(m.library_id, sh.library_id) `
	rows, err := s.db.QueryContext(ctx, `SELECT `+mediaCols+`,
		  l.id, l.name, l.language, COALESCE(m.title, sh.title, ''), m.year, sh.id, se.number, e.number
		FROM sc_media_files mf`+joins+where, args...)
	if err != nil {
		return nil, fmt.Errorf("optimize media: %w", err)
	}
	out := []OptimizeMedia{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var om OptimizeMedia
		mf, err := scanMedia(rows, &om.LibraryID, &om.LibraryName, &om.LibraryLanguage, &om.Title, &om.Year,
			&om.ShowID, &om.Season, &om.Episode)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("optimize media: %w", err)
		}
		om.MediaFile = mf
		om.Kind = model.KindMovie
		if mf.EpisodeID != nil {
			om.Kind = model.KindEpisode
		}
		index[mf.ID] = len(out)
		out = append(out, om)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	srows, err := s.db.QueryContext(ctx, `SELECT st.media_file_id, `+prefixCols("st.", streamCols)+`
		FROM sc_streams st JOIN sc_media_files mf ON mf.id = st.media_file_id`+joins+where+` ORDER BY st.media_file_id, st.idx`, args...)
	if err != nil {
		return nil, fmt.Errorf("optimize streams: %w", err)
	}
	for srows.Next() {
		var owner uuid.UUID
		st, err := scanStream(srows, &owner)
		if err != nil {
			srows.Close()
			return nil, err
		}
		if i, ok := index[owner]; ok {
			out[i].Streams = append(out[i].Streams, st)
		}
	}
	srows.Close()
	if err := srows.Err(); err != nil {
		return nil, err
	}

	xrows, err := s.db.QueryContext(ctx, `SELECT x.media_file_id, x.id, x.file_path, x.language, x.format, x.is_forced
		FROM sc_external_subtitles x JOIN sc_media_files mf ON mf.id = x.media_file_id`+joins+where+
		` ORDER BY x.language, x.file_path`, args...)
	if err != nil {
		return nil, fmt.Errorf("optimize subtitles: %w", err)
	}
	defer xrows.Close()
	for xrows.Next() {
		var (
			owner uuid.UUID
			sub   model.ExternalSubtitle
			lang  sql.NullString
		)
		if err := xrows.Scan(&owner, &sub.ID, &sub.FilePath, &lang, &sub.Format, &sub.IsForced); err != nil {
			return nil, err
		}
		sub.Language = ptrString(lang)
		if i, ok := index[owner]; ok {
			out[i].Subtitles = append(out[i].Subtitles, sub)
		}
	}
	return out, xrows.Err()
}

// OptimizeProfileRow je uložený přepis profilu.
type OptimizeProfileRow struct {
	Kind      string     `json:"kind"`
	LibraryID *uuid.UUID `json:"library_id,omitempty"`
	ShowID    *uuid.UUID `json:"show_id,omitempty"`
	JSON      string     `json:"-"`
}

// ListOptimizeProfiles vrátí všechny přepisy profilů.
func (s *Store) ListOptimizeProfiles(ctx context.Context) ([]OptimizeProfileRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, library_id, show_id, profile_json FROM sc_optimize_profiles`)
	if err != nil {
		return nil, fmt.Errorf("optimize profiles: %w", err)
	}
	defer rows.Close()
	out := []OptimizeProfileRow{}
	for rows.Next() {
		var r OptimizeProfileRow
		if err := rows.Scan(&r.Kind, &r.LibraryID, &r.ShowID, &r.JSON); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveOptimizeProfile uloží přepis profilu; prázdný JSON ho smaže.
func (s *Store) SaveOptimizeProfile(ctx context.Context, r OptimizeProfileRow) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sc_optimize_profiles
		WHERE kind = ?1 AND COALESCE(library_id, '') = COALESCE(?2, '') AND COALESCE(show_id, '') = COALESCE(?3, '')`,
		r.Kind, r.LibraryID, r.ShowID); err != nil {
		return fmt.Errorf("optimize profile: %w", err)
	}
	if r.JSON == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO sc_optimize_profiles (kind, library_id, show_id, profile_json)
		VALUES (?1, ?2, ?3, ?4)`, r.Kind, r.LibraryID, r.ShowID, r.JSON); err != nil {
		if corestorage.IsForeignKeyViolation(err) {
			return ErrNotFound
		}
		return fmt.Errorf("optimize profile: %w", err)
	}
	return nil
}

// prefixCols přidá alias tabulky ke každému sloupci seznamu.
func prefixCols(prefix, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = prefix + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}
