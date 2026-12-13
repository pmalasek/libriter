package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	corestorage "mediater/internal/core/storage"
)

// Stavy úlohy převodu (viz migrace 018).
const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobVerifying = "verifying"
	JobReady     = "ready"
	JobSwapping  = "swapping"
	JobDone      = "done"
	JobRestoring = "restoring"
	JobRestored  = "restored"
	JobPaused    = "paused"
	JobError     = "error"
	JobCancelled = "cancelled"
)

// ActiveJobStates jsou stavy rozpracované úlohy (nejvýš jedna na soubor).
var ActiveJobStates = []string{JobQueued, JobRunning, JobVerifying, JobReady, JobSwapping, JobRestoring, JobPaused}

// FileMove je jeden přesun při výměně nebo obnově (cesty relativní k VIDEO_ROOT).
type FileMove struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Kind: original (zdroj do .originals), subtitle (vložené externí
	// titulky do .originals), output (výsledek na místo), extracted
	// (vyjmuté ASS vedle videa), trash (výsledek do koše při obnově).
	Kind string `json:"kind"`
}

// OptimizeJob je úloha trvalého převodu souboru. Plán a profil jsou JSON
// balíku optimize (storage na něm nezávisí).
type OptimizeJob struct {
	ID          uuid.UUID       `json:"id"`
	MediaID     *uuid.UUID      `json:"media_id,omitempty"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	SourcePath  string          `json:"source_path"`
	SourceSize  int64           `json:"source_size"`
	SourceMtime *int64          `json:"-"`
	Profile     json.RawMessage `json:"profile,omitempty"`
	Plan        json.RawMessage `json:"plan,omitempty"`
	State       string          `json:"state"`
	// Forced: správce úlohu spustil ručně – převede se i mimo okno a při
	// vypnuté frontě.
	Forced bool `json:"forced"`
	// Score je priorita (optimize.Score.Value): vyšší jde dřív.
	Score float64 `json:"score"`
	// EstSeconds: odhad doby převodu v sekundách (optimize.EstimateCost).
	EstSeconds float64    `json:"est_seconds"`
	Progress   float64    `json:"progress"`
	Speed      *float64   `json:"speed,omitempty"`
	ETA        *int       `json:"eta_seconds,omitempty"`
	WorkDir    *string    `json:"-"`
	TargetPath *string    `json:"target_path,omitempty"`
	BackupPath *string    `json:"backup_path,omitempty"`
	Moves      []FileMove `json:"moves,omitempty"`
	ResultSize *int64     `json:"result_size,omitempty"`
	BackupSize *int64     `json:"backup_size,omitempty"`
	Error      *string    `json:"error,omitempty"`
	CreatedBy  *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Version je otisk verze zdroje: velikost a čas změny (jako service.MediaVersion).
func (j OptimizeJob) Version() string {
	v := fmt.Sprintf("%d", j.SourceSize)
	if j.SourceMtime != nil {
		v += fmt.Sprintf("@%d", *j.SourceMtime)
	}
	return v
}

const jobCols = `id, media_file_id, kind, title, source_path, source_size, source_mtime, profile_json, plan_json,
	state, progress, speed, eta_seconds, work_dir, target_path, backup_path, moves_json, result_size, backup_size,
	error, created_by, created_at, started_at, finished_at, updated_at, forced, score, est_seconds`

func scanJob(sc interface{ Scan(...any) error }) (*OptimizeJob, error) {
	var (
		j                         OptimizeJob
		mediaID, createdBy, moves sql.NullString
		profile, plan             string
	)
	err := sc.Scan(&j.ID, &mediaID, &j.Kind, &j.Title, &j.SourcePath, &j.SourceSize, &j.SourceMtime, &profile, &plan,
		&j.State, &j.Progress, &j.Speed, &j.ETA, &j.WorkDir, &j.TargetPath, &j.BackupPath, &moves, &j.ResultSize,
		&j.BackupSize, &j.Error, &createdBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.UpdatedAt, &j.Forced, &j.Score, &j.EstSeconds)
	if err != nil {
		return nil, err
	}
	j.Profile, j.Plan = json.RawMessage(profile), json.RawMessage(plan)
	if mediaID.Valid {
		if id, err := uuid.Parse(mediaID.String); err == nil {
			j.MediaID = &id
		}
	}
	if createdBy.Valid {
		if id, err := uuid.Parse(createdBy.String); err == nil {
			j.CreatedBy = &id
		}
	}
	if moves.Valid && moves.String != "" {
		if err := json.Unmarshal([]byte(moves.String), &j.Moves); err != nil {
			return nil, fmt.Errorf("deník přesunů úlohy %s: %w", j.ID, err)
		}
	}
	return &j, nil
}

// InsertOptimizeJob založí úlohu ve stavu queued. ErrConflict, když už pro
// soubor rozpracovaná úloha je.
func (s *Store) InsertOptimizeJob(ctx context.Context, j *OptimizeJob) error {
	if j.ID == uuid.Nil {
		j.ID = uuid.New()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sc_optimize_jobs (id, media_file_id, kind, title, source_path, source_size, source_mtime,
		  profile_json, plan_json, state, created_by, score, est_seconds)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, 'queued', ?10, ?11, ?12)`,
		j.ID, j.MediaID, j.Kind, j.Title, j.SourcePath, j.SourceSize, j.SourceMtime, string(j.Profile), string(j.Plan),
		j.CreatedBy, j.Score, j.EstSeconds)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("insert optimize job: %w", err)
	}
	j.State = JobQueued
	return nil
}

// GetOptimizeJob načte úlohu.
func (s *Store) GetOptimizeJob(ctx context.Context, id uuid.UUID) (*OptimizeJob, error) {
	j, err := scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobCols+` FROM sc_optimize_jobs WHERE id = ?1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

// ListOptimizeJobs vrátí úlohy ve stavech states (prázdné = všechny):
// rozpracované podle pořadí ve frontě, ostatní od nejnovější.
func (s *Store) ListOptimizeJobs(ctx context.Context, states []string, limit int) ([]OptimizeJob, error) {
	if limit <= 0 {
		limit = 500
	}
	statesJSON, _ := json.Marshal(states)
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+jobCols+` FROM sc_optimize_jobs
		WHERE ?1 = '[]' OR ?1 = 'null' OR state IN (SELECT value FROM json_each(?1))
		ORDER BY CASE state WHEN 'swapping' THEN 0 WHEN 'restoring' THEN 0 WHEN 'running' THEN 1 WHEN 'verifying' THEN 1
		  WHEN 'ready' THEN 2 WHEN 'queued' THEN 3 WHEN 'paused' THEN 4 ELSE 5 END,
		  CASE WHEN state = 'queued' THEN forced END DESC,
		  CASE WHEN state = 'queued' THEN score END DESC,
		  CASE WHEN state IN ('queued', 'paused') THEN created_at END ASC,
		  COALESCE(finished_at, updated_at) DESC
		LIMIT ?2`, string(statesJSON), limit)
	if err != nil {
		return nil, fmt.Errorf("list optimize jobs: %w", err)
	}
	defer rows.Close()
	out := []OptimizeJob{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *j)
	}
	return out, rows.Err()
}

// NextOptimizeJob vrátí další úlohu ve stavu state: vynucené první, jinak
// nejstarší. forcedOnly = jen vynucené. ErrNotFound, když žádná není.
func (s *Store) NextOptimizeJob(ctx context.Context, state string, forcedOnly bool) (*OptimizeJob, error) {
	j, err := scanJob(s.db.QueryRowContext(ctx, `
		SELECT `+jobCols+` FROM sc_optimize_jobs WHERE state = ?1 AND (forced = 1 OR NOT ?2)
		ORDER BY forced DESC, score DESC, created_at, id LIMIT 1`, state, forcedOnly))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

// JobBrief je stav rozpracované úlohy souboru (bez plánu – pro seznamy).
type JobBrief struct {
	ID       uuid.UUID `json:"id"`
	State    string    `json:"state"`
	Progress float64   `json:"progress"`
	Forced   bool      `json:"forced,omitempty"`
}

// ActiveJobsFor vrátí rozpracované úlohy zadaných souborů.
func (s *Store) ActiveJobsFor(ctx context.Context, mediaIDs []uuid.UUID) (map[uuid.UUID]JobBrief, error) {
	out := map[uuid.UUID]JobBrief{}
	if len(mediaIDs) == 0 {
		return out, nil
	}
	ids, _ := json.Marshal(mediaIDs)
	states, _ := json.Marshal(ActiveJobStates)
	rows, err := s.db.QueryContext(ctx, `
		SELECT media_file_id, id, state, progress, forced FROM sc_optimize_jobs
		WHERE media_file_id IN (SELECT value FROM json_each(?1)) AND state IN (SELECT value FROM json_each(?2))`,
		string(ids), string(states))
	if err != nil {
		return nil, fmt.Errorf("active optimize jobs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			media uuid.UUID
			b     JobBrief
		)
		if err := rows.Scan(&media, &b.ID, &b.State, &b.Progress, &b.Forced); err != nil {
			return nil, err
		}
		out[media] = b
	}
	return out, rows.Err()
}

// liteJobCols jsou sloupce úlohy bez plánu, profilu a deníku (výpisy po stránkách).
const liteJobCols = `id, media_file_id, kind, title, source_path, source_size, source_mtime, '', '',
	state, progress, speed, eta_seconds, work_dir, target_path, backup_path, NULL, result_size, backup_size,
	error, created_by, created_at, started_at, finished_at, updated_at, forced, score, est_seconds`

// JobFilter vybírá úlohy pro výpis po stránkách a hromadné akce.
type JobFilter struct {
	States []string // prázdné = všechny
	// Search hledá v názvu a cestách (bez ohledu na velikost písmen).
	Search string
	// WithBackup: jen úlohy s uloženým originálem.
	WithBackup bool
	IDs        []uuid.UUID // nil = bez omezení
	Page       int
	PerPage    int // 0 = bez stránkování
}

func (f JobFilter) where() (string, []any) {
	states, _ := json.Marshal(f.States)
	where := `(?1 = '[]' OR ?1 = 'null' OR state IN (SELECT value FROM json_each(?1)))`
	args := []any{string(states)}
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+strings.ToLower(q)+"%")
		n := len(args)
		where += fmt.Sprintf(` AND (lower(title) LIKE ?%d OR lower(source_path) LIKE ?%d OR lower(COALESCE(target_path, '')) LIKE ?%d)`, n, n, n)
	}
	if f.WithBackup {
		where += ` AND backup_path IS NOT NULL AND backup_path != ''`
	}
	if f.IDs != nil {
		ids, _ := json.Marshal(f.IDs)
		args = append(args, string(ids))
		where += fmt.Sprintf(` AND id IN (SELECT value FROM json_each(?%d))`, len(args))
	}
	return where, args
}

// JobPage je stránka úloh s celkovým počtem a součty velikostí.
type JobPage struct {
	Jobs       []OptimizeJob
	Total      int
	SourceSize int64 // součet velikostí zdrojů
	ResultSize int64 // součet velikostí výsledků
	BackupSize int64 // součet velikostí uložených originálů
}

// PageOptimizeJobs vrátí stránku úloh bez plánu a profilu, řazenou jako fronta.
func (s *Store) PageOptimizeJobs(ctx context.Context, f JobFilter) (*JobPage, error) {
	where, args := f.where()
	out := &JobPage{Jobs: []OptimizeJob{}}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(source_size), 0), COALESCE(SUM(result_size), 0),
		COALESCE(SUM(backup_size), 0) FROM sc_optimize_jobs WHERE `+where, args...).
		Scan(&out.Total, &out.SourceSize, &out.ResultSize, &out.BackupSize); err != nil {
		return nil, fmt.Errorf("count optimize jobs: %w", err)
	}
	limit, offset := -1, 0
	if f.PerPage > 0 {
		limit, offset = f.PerPage, max(f.Page-1, 0)*f.PerPage
	}
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+liteJobCols+` FROM sc_optimize_jobs WHERE `+where+`
		ORDER BY CASE state WHEN 'swapping' THEN 0 WHEN 'restoring' THEN 0 WHEN 'running' THEN 1 WHEN 'verifying' THEN 1
		  WHEN 'ready' THEN 2 WHEN 'queued' THEN 3 WHEN 'paused' THEN 4 ELSE 5 END,
		  CASE WHEN state = 'queued' THEN forced END DESC,
		  CASE WHEN state = 'queued' THEN score END DESC,
		  CASE WHEN state IN ('queued', 'paused') THEN created_at END ASC,
		  COALESCE(finished_at, updated_at) DESC, id
		`+fmt.Sprintf("LIMIT ?%d OFFSET ?%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("page optimize jobs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		j.Profile, j.Plan = nil, nil
		out.Jobs = append(out.Jobs, *j)
	}
	return out, rows.Err()
}

// OptimizeJobIDs vrátí ID úloh podle filtru (hromadné akce „vše podle filtru“).
func (s *Store) OptimizeJobIDs(ctx context.Context, f JobFilter) ([]uuid.UUID, error) {
	where, args := f.where()
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM sc_optimize_jobs WHERE `+where+` ORDER BY created_at, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("optimize job ids: %w", err)
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CountOptimizeJobs vrátí počty úloh podle stavu.
func (s *Store) CountOptimizeJobs(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT state, COUNT(*) FROM sc_optimize_jobs GROUP BY state`)
	if err != nil {
		return nil, fmt.Errorf("count optimize jobs: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var (
			state string
			n     int
		)
		if err := rows.Scan(&state, &n); err != nil {
			return nil, err
		}
		out[state] = n
	}
	return out, rows.Err()
}

// PendingJob je úloha, kterou převod ještě čeká – pro odhad zbývající doby
// a přepočet skóre.
type PendingJob struct {
	ID          uuid.UUID
	MediaID     *uuid.UUID
	State       string
	Progress    float64
	Plan        json.RawMessage
	SourceSize  int64
	DurationSec *float64
}

// PendingOptimizeJobs vrátí úlohy ve stavech queued, running, verifying
// a paused s délkou souboru.
func (s *Store) PendingOptimizeJobs(ctx context.Context) ([]PendingJob, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT j.id, j.media_file_id, j.state, j.progress, j.plan_json, j.source_size, mf.duration_sec
		FROM sc_optimize_jobs j LEFT JOIN sc_media_files mf ON mf.id = j.media_file_id
		WHERE j.state IN ('queued', 'running', 'verifying', 'paused')`)
	if err != nil {
		return nil, fmt.Errorf("pending optimize jobs: %w", err)
	}
	defer rows.Close()
	out := []PendingJob{}
	for rows.Next() {
		var (
			p     PendingJob
			media sql.NullString
			plan  string
		)
		if err := rows.Scan(&p.ID, &media, &p.State, &p.Progress, &plan, &p.SourceSize, &p.DurationSec); err != nil {
			return nil, err
		}
		p.Plan = json.RawMessage(plan)
		if media.Valid {
			if id, err := uuid.Parse(media.String); err == nil {
				p.MediaID = &id
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// JobEstimate je přepočítaná priorita a odhad doby úlohy.
type JobEstimate struct {
	Score      float64
	EstSeconds float64
}

// SetOptimizeScores uloží nové skóre a odhad doby úloh ve frontě (jedna
// transakce).
func (s *Store) SetOptimizeScores(ctx context.Context, est map[uuid.UUID]JobEstimate) error {
	if len(est) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	stmt, err := tx.PrepareContext(ctx, `UPDATE sc_optimize_jobs SET score = ?2, est_seconds = ?3
		WHERE id = ?1 AND state = 'queued' AND (score != ?2 OR est_seconds != ?3)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for id, e := range est {
		if _, err := stmt.ExecContext(ctx, id, e.Score, e.EstSeconds); err != nil {
			return fmt.Errorf("optimize score: %w", err)
		}
	}
	return tx.Commit()
}

// QueueEstimate je souhrn čekající práce fronty.
type QueueEstimate struct {
	Pending    int
	Seconds    float64 // zbývající odhad (u běžících podle postupu)
	SourceSize int64
}

// OptimizeQueueEstimate sečte úlohy, které převod ještě čeká (queued,
// running, verifying, paused), a jejich odhad doby.
func (s *Store) OptimizeQueueEstimate(ctx context.Context) (QueueEstimate, error) {
	var e QueueEstimate
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(est_seconds * (1 - MIN(MAX(progress, 0), 1))), 0), COALESCE(SUM(source_size), 0)
		FROM sc_optimize_jobs WHERE state IN ('queued', 'running', 'verifying', 'paused')`).Scan(&e.Pending, &e.Seconds, &e.SourceSize)
	if err != nil {
		return e, fmt.Errorf("optimize queue estimate: %w", err)
	}
	return e, nil
}

// InsertOptimizeJobs založí úlohy ve stavu queued po dávkách v transakcích.
// conflicts = soubory, které už rozpracovanou úlohu mají.
func (s *Store) InsertOptimizeJobs(ctx context.Context, jobs []*OptimizeJob) (inserted, conflicts int, err error) {
	const batch = 500
	for from := 0; from < len(jobs); from += batch {
		n, c, err := s.insertJobBatch(ctx, jobs[from:min(from+batch, len(jobs))])
		if err != nil {
			return inserted, conflicts, err
		}
		inserted += n
		conflicts += c
	}
	return inserted, conflicts, nil
}

func (s *Store) insertJobBatch(ctx context.Context, jobs []*OptimizeJob) (inserted, conflicts int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO sc_optimize_jobs (id, media_file_id, kind, title, source_path, source_size, source_mtime,
		  profile_json, plan_json, state, created_by, score, est_seconds)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, 'queued', ?10, ?11, ?12)`)
	if err != nil {
		return 0, 0, err
	}
	defer stmt.Close()
	for _, j := range jobs {
		if j.ID == uuid.Nil {
			j.ID = uuid.New()
		}
		_, err := stmt.ExecContext(ctx, j.ID, j.MediaID, j.Kind, j.Title, j.SourcePath, j.SourceSize, j.SourceMtime,
			string(j.Profile), string(j.Plan), j.CreatedBy, j.Score, j.EstSeconds)
		switch {
		case isUniqueViolation(err):
			conflicts++
		case err != nil:
			return 0, 0, fmt.Errorf("insert optimize job: %w", err)
		default:
			j.State = JobQueued
			inserted++
		}
	}
	return inserted, conflicts, tx.Commit()
}

// OptimizeSpeedSample je rychlost dokončeného převodu.
type OptimizeSpeedSample struct {
	VideoOp       string
	Width, Height int
	Speed         float64
}

// OptimizeSpeedSamples vrátí rychlosti posledních převodů (pro odhad ceny).
func (s *Store) OptimizeSpeedSamples(ctx context.Context, limit int) ([]OptimizeSpeedSample, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(json_extract(plan_json, '$.video.op'), ''), COALESCE(json_extract(plan_json, '$.video.width'), 0),
		  COALESCE(json_extract(plan_json, '$.video.height'), 0), speed
		FROM sc_optimize_jobs
		WHERE speed > 0 AND state IN ('ready', 'swapping', 'done', 'restoring', 'restored')
		ORDER BY COALESCE(finished_at, updated_at) DESC LIMIT ?1`, limit)
	if err != nil {
		return nil, fmt.Errorf("optimize speeds: %w", err)
	}
	defer rows.Close()
	out := []OptimizeSpeedSample{}
	for rows.Next() {
		var x OptimizeSpeedSample
		if err := rows.Scan(&x.VideoOp, &x.Width, &x.Height, &x.Speed); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// OptimizeInterest je zájem o soubor pro prioritu převodu.
type OptimizeInterest struct {
	InProgress, Watchlist, Recent bool
}

// OptimizeInterests vrátí soubory, o které je zájem: rozkoukaný film,
// seriál sledovaný od watchingSince, film či seriál na seznamu „chci
// vidět“, soubor přidaný od recentSince.
func (s *Store) OptimizeInterests(ctx context.Context, watchingSince, recentSince time.Time) (map[uuid.UUID]OptimizeInterest, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT mf.id, 1 FROM sc_media_files mf
		  JOIN sc_watch_progress wp ON wp.movie_id = mf.movie_id
		  WHERE wp.completed = 0 AND wp.position_sec > 0
		UNION
		SELECT mf.id, 1 FROM sc_media_files mf
		  JOIN sc_episodes e ON e.id = mf.episode_id JOIN sc_seasons se ON se.id = e.season_id
		  WHERE se.show_id IN (SELECT se2.show_id FROM sc_watch_progress wp
		    JOIN sc_episodes e2 ON e2.id = wp.episode_id JOIN sc_seasons se2 ON se2.id = e2.season_id
		    WHERE wp.recorded_at >= ?1)
		UNION
		SELECT mf.id, 2 FROM sc_media_files mf JOIN sc_watchlist w ON w.movie_id = mf.movie_id
		UNION
		SELECT mf.id, 2 FROM sc_media_files mf
		  JOIN sc_episodes e ON e.id = mf.episode_id JOIN sc_seasons se ON se.id = e.season_id
		  JOIN sc_watchlist w ON w.show_id = se.show_id
		UNION
		SELECT mf.id, 3 FROM sc_media_files mf WHERE mf.created_at >= ?2`,
		corestorage.SQLiteTime(watchingSince), corestorage.SQLiteTime(recentSince))
	if err != nil {
		return nil, fmt.Errorf("optimize interest: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]OptimizeInterest{}
	for rows.Next() {
		var (
			id   uuid.UUID
			kind int
		)
		if err := rows.Scan(&id, &kind); err != nil {
			return nil, err
		}
		in := out[id]
		switch kind {
		case 1:
			in.InProgress = true
		case 2:
			in.Watchlist = true
		case 3:
			in.Recent = true
		}
		out[id] = in
	}
	return out, rows.Err()
}

// JobUpdate jsou měněné údaje úlohy; nil = beze změny.
type JobUpdate struct {
	Progress   *float64
	Speed      *float64
	ETA        *int
	WorkDir    *string
	TargetPath *string
	BackupPath *string
	Moves      *[]FileMove
	ResultSize *int64
	BackupSize *int64
	// Error: "" smaže chybu, jinak ji nastaví.
	Error    *string
	Started  bool // started_at = teď
	Finished bool // finished_at = teď
	// Reset vynuluje postup (opakování, návrat do fronty).
	Reset bool
	// Forced nastaví nebo smaže příznak ručního spuštění.
	Forced *bool
}

// FinishedStates jsou stavy úloh, se kterými už fronta nic nedělá.
var FinishedStates = []string{JobDone, JobRestored, JobError, JobCancelled}

// finishedWhere vybírá úlohy, které vyčištění fronty smaže.
const finishedWhere = `state IN ('restored', 'error', 'cancelled') OR (state = 'done' AND backup_path IS NULL)`

// CountFinishedOptimizeJobs vrátí, kolik úloh vyčištění fronty smaže.
func (s *Store) CountFinishedOptimizeJobs(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sc_optimize_jobs WHERE `+finishedWhere).Scan(&n)
	return n, err
}

// ClearFinishedOptimizeJobs smaže z fronty dokončené úlohy: zrušené,
// chybné, obnovené a hotové bez uloženého originálu. Hotové s originálem
// zůstanou – jde je ještě obnovit (Originály).
func (s *Store) ClearFinishedOptimizeJobs(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sc_optimize_jobs WHERE `+finishedWhere)
	if err != nil {
		return 0, fmt.Errorf("clear optimize jobs: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// UpdateOptimizeJob změní stav úlohy na to (prázdné = ponechat) a údaje u,
// jen když je úloha v jednom ze stavů from (prázdné = v libovolném).
// Vrací, jestli se úloha změnila.
func (s *Store) UpdateOptimizeJob(ctx context.Context, id uuid.UUID, from []string, to string, u JobUpdate) (bool, error) {
	return updateJob(ctx, s.db, id, from, to, u)
}

func updateJob(ctx context.Context, q querier, id uuid.UUID, from []string, to string, u JobUpdate) (bool, error) {
	set := []string{"updated_at = CURRENT_TIMESTAMP"}
	args := []any{id}
	add := func(col string, v any) {
		args = append(args, v)
		set = append(set, fmt.Sprintf("%s = ?%d", col, len(args)))
	}
	if to != "" {
		add("state", to)
	}
	if u.Reset {
		set = append(set, "progress = 0", "speed = NULL", "eta_seconds = NULL", "error = NULL", "started_at = NULL",
			"finished_at = NULL", "result_size = NULL")
	}
	if u.Progress != nil {
		add("progress", *u.Progress)
	}
	if u.Speed != nil {
		add("speed", *u.Speed)
	}
	if u.ETA != nil {
		add("eta_seconds", *u.ETA)
	}
	if u.WorkDir != nil {
		add("work_dir", nullStr(*u.WorkDir))
	}
	if u.TargetPath != nil {
		add("target_path", nullStr(*u.TargetPath))
	}
	if u.BackupPath != nil {
		add("backup_path", nullStr(*u.BackupPath))
	}
	if u.Moves != nil {
		var v any
		if len(*u.Moves) > 0 {
			b, err := json.Marshal(*u.Moves)
			if err != nil {
				return false, err
			}
			v = string(b)
		}
		add("moves_json", v)
	}
	if u.ResultSize != nil {
		add("result_size", *u.ResultSize)
	}
	if u.BackupSize != nil {
		add("backup_size", *u.BackupSize)
	}
	if u.Error != nil {
		add("error", nullStr(*u.Error))
	}
	if u.Forced != nil {
		add("forced", *u.Forced)
	}
	if u.Started {
		set = append(set, "started_at = CURRENT_TIMESTAMP")
	}
	if u.Finished {
		set = append(set, "finished_at = CURRENT_TIMESTAMP")
	}
	where := "id = ?1"
	if len(from) > 0 {
		b, _ := json.Marshal(from)
		args = append(args, string(b))
		where += fmt.Sprintf(" AND state IN (SELECT value FROM json_each(?%d))", len(args))
	}
	res, err := q.ExecContext(ctx, `UPDATE sc_optimize_jobs SET `+strings.Join(set, ", ")+` WHERE `+where, args...)
	if isUniqueViolation(err) {
		return false, ErrConflict // soubor už má jinou rozpracovanou úlohu
	}
	if err != nil {
		return false, fmt.Errorf("update optimize job: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SwapInput je zápis výměny (nebo obnovy) souboru do knihovny.
type SwapInput struct {
	MediaID uuid.UUID
	// OldPath je cesta, kterou má řádek mít před výměnou; jinak ErrConflict.
	OldPath string
	// Media je nový stav souboru (FilePath = nová cesta, Probe nového souboru).
	Media SaveMediaInput
	// Job se v téže transakci přepne do stavu JobState s údaji JobUpdate.
	JobID     uuid.UUID
	JobFrom   string
	JobState  string
	JobUpdate JobUpdate
}

// SwapMedia v jedné transakci přepíše stávající řádek sc_media_files na nový
// soubor (cesta, velikost, údaje ffprobe, stopy, externí titulky) a dokončí
// úlohu. ID souboru zůstává, takže párování, historie i rozkoukanost platí dál.
func (s *Store) SwapMedia(ctx context.Context, in SwapInput) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	var (
		cur       string
		movieID   sql.NullString
		episodeID sql.NullString
	)
	err = tx.QueryRowContext(ctx, `SELECT file_path, movie_id, episode_id FROM sc_media_files WHERE id = ?1`, in.MediaID).
		Scan(&cur, &movieID, &episodeID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if cur != in.OldPath {
		return fmt.Errorf("%w: soubor je v knihovně pod %s, čekal se %s", ErrConflict, cur, in.OldPath)
	}
	if in.Media.FilePath != in.OldPath {
		var other uuid.UUID
		err := tx.QueryRowContext(ctx, `SELECT id FROM sc_media_files WHERE file_path = ?1`, in.Media.FilePath).Scan(&other)
		if err == nil {
			return fmt.Errorf("%w: cesta %s už v knihovně je", ErrConflict, in.Media.FilePath)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	var mtime any
	if !in.Media.ModTime.IsZero() {
		mtime = in.Media.ModTime.UTC()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sc_media_files SET file_path = ?2, size_bytes = ?3, mtime = ?4 WHERE id = ?1`,
		in.MediaID, in.Media.FilePath, in.Media.SizeBytes, mtime); err != nil {
		return fmt.Errorf("swap media: %w", err)
	}
	if err := saveMediaDetails(ctx, tx, in.MediaID, in.Media); err != nil {
		return err
	}
	ok, err := updateJob(ctx, tx, in.JobID, []string{in.JobFrom}, in.JobState, in.JobUpdate)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: úloha %s není ve stavu %s", ErrConflict, in.JobID, in.JobFrom)
	}
	return tx.Commit()
}

// MediaPlayedSince řekne, jestli někdo soubor od since přehrával (přehrávač
// ukládá pozici každých pár sekund, i při přímém přehrání bez HLS).
func (s *Store) MediaPlayedSince(ctx context.Context, mediaID uuid.UUID, since time.Time) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sc_playback WHERE media_file_id = ?1 AND last_at >= ?2`, mediaID, corestorage.SQLiteTime(since)).Scan(&n)
	return n > 0, err
}
