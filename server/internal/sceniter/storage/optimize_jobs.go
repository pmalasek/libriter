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
	Profile     json.RawMessage `json:"profile"`
	Plan        json.RawMessage `json:"plan"`
	State       string          `json:"state"`
	// Forced: správce úlohu spustil ručně – převede se i mimo okno a při
	// vypnuté frontě.
	Forced     bool       `json:"forced"`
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
	error, created_by, created_at, started_at, finished_at, updated_at, forced`

func scanJob(sc interface{ Scan(...any) error }) (*OptimizeJob, error) {
	var (
		j                         OptimizeJob
		mediaID, createdBy, moves sql.NullString
		profile, plan             string
	)
	err := sc.Scan(&j.ID, &mediaID, &j.Kind, &j.Title, &j.SourcePath, &j.SourceSize, &j.SourceMtime, &profile, &plan,
		&j.State, &j.Progress, &j.Speed, &j.ETA, &j.WorkDir, &j.TargetPath, &j.BackupPath, &moves, &j.ResultSize,
		&j.BackupSize, &j.Error, &createdBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.UpdatedAt, &j.Forced)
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
		  profile_json, plan_json, state, created_by)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, 'queued', ?10)`,
		j.ID, j.MediaID, j.Kind, j.Title, j.SourcePath, j.SourceSize, j.SourceMtime, string(j.Profile), string(j.Plan),
		j.CreatedBy)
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
		ORDER BY forced DESC, created_at, id LIMIT 1`, state, forcedOnly))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

// ActiveOptimizeJobs vrátí rozpracované úlohy podle souboru (pro seznam).
func (s *Store) ActiveOptimizeJobs(ctx context.Context) (map[uuid.UUID]OptimizeJob, error) {
	jobs, err := s.ListOptimizeJobs(ctx, ActiveJobStates, 100000)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]OptimizeJob, len(jobs))
	for _, j := range jobs {
		if j.MediaID != nil {
			out[*j.MediaID] = j
		}
	}
	return out, nil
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

// ClearFinishedOptimizeJobs smaže z fronty dokončené úlohy: zrušené,
// chybné, obnovené a hotové bez uloženého originálu. Hotové s originálem
// zůstanou – jde je ještě obnovit (Originály).
func (s *Store) ClearFinishedOptimizeJobs(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sc_optimize_jobs
		WHERE state IN ('restored', 'error', 'cancelled') OR (state = 'done' AND backup_path IS NULL)`)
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
