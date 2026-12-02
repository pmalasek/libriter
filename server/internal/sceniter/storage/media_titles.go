package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// MediaTitle je titul, ke kterému patří soubor: film, nebo díl seriálu.
type MediaTitle struct {
	MovieID      *uuid.UUID `json:"movie_id,omitempty"`
	MovieTitle   *string    `json:"movie_title,omitempty"`
	MovieYear    *int       `json:"movie_year,omitempty"`
	ShowID       *uuid.UUID `json:"show_id,omitempty"`
	ShowTitle    *string    `json:"show_title,omitempty"`
	Season       *int       `json:"season,omitempty"`
	EpisodeID    *uuid.UUID `json:"episode_id,omitempty"`
	Episode      *int       `json:"episode,omitempty"`
	EpisodeTitle *string    `json:"episode_title,omitempty"`
}

// MediaTitles vrátí tituly souborů podle ID. Soubor, který mezitím zmizel,
// ve výsledku chybí.
func (s *Store) MediaTitles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]MediaTitle, error) {
	out := make(map[uuid.UUID]MediaTitle, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.movie_id, m.title, m.year,
		  sh.id, sh.title, se.number, f.episode_id, e.number, e.title
		FROM sc_media_files f
		LEFT JOIN sc_movies m ON m.id = f.movie_id
		LEFT JOIN sc_episodes e ON e.id = f.episode_id
		LEFT JOIN sc_seasons se ON se.id = e.season_id
		LEFT JOIN sc_shows sh ON sh.id = se.show_id
		WHERE f.id IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("media titles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id                             uuid.UUID
			t                              MediaTitle
			movieTitle, showTitle, epTitle sql.NullString
			movieYear, season, episode     sql.NullInt64
		)
		if err := rows.Scan(&id, &t.MovieID, &movieTitle, &movieYear,
			&t.ShowID, &showTitle, &season, &t.EpisodeID, &episode, &epTitle); err != nil {
			return nil, fmt.Errorf("media titles: %w", err)
		}
		t.MovieTitle, t.MovieYear = ptrString(movieTitle), ptrInt(movieYear)
		t.ShowTitle, t.Season, t.Episode, t.EpisodeTitle = ptrString(showTitle), ptrInt(season), ptrInt(episode), ptrString(epTitle)
		out[id] = t
	}
	return out, rows.Err()
}
