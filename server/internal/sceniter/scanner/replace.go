package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/storage"
)

// OriginalsDir je složka originálů nahrazených převodem v každé knihovně.
// Začíná tečkou, takže ji skener přeskakuje; nic se z ní samo nemaže.
const OriginalsDir = ".originals"

// MoveRestore je druh přesunu obnovy originálu v deníku úlohy (vrací se po
// přerušené obnově zvlášť od přesunů výměny).
const MoveRestore = "restore"

// WorkDir je skrytá pracovní složka převodů v každé knihovně – na stejném
// souborovém systému jako videa, aby výměna byla jen přejmenování.
const WorkDir = ".optimize"

var (
	// ErrSourceChanged: zdroj se od zařazení změnil, zmizel, nebo ho
	// knihovna vede jinde.
	ErrSourceChanged = errors.New("zdrojový soubor se změnil")
	// ErrTargetExists: vedle zdroje už leží soubor s cílovým názvem.
	ErrTargetExists = errors.New("cílový soubor už existuje")
	// ErrNotWritable: do složky videa nejde zapisovat (knihovna jen pro čtení).
	ErrNotWritable = errors.New("do složky videa nejde zapisovat")
	// ErrUnclear: po přerušené výměně nejde poznat, kde soubor je – obě
	// verze zůstávají k ruční kontrole.
	ErrUnclear = errors.New("stav souborů po přerušené výměně je nejasný")
)

// Writable ověří, že do složky souboru rel jde zapisovat (zkušební soubor
// s tečkou, který skener ignoruje).
func (s *Scanner) Writable(rel string) error {
	f, err := os.CreateTemp(filepath.Dir(s.abs(rel)), ".sceniter-write-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotWritable, err)
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// WorkPath vrátí pracovní složku úlohy v knihovně souboru rel (relativní).
func WorkPath(rel string, job uuid.UUID) string {
	top, _, _ := strings.Cut(rel, "/")
	return path.Join(top, WorkDir, job.String())
}

// Abs vrátí absolutní cestu k rel v knihovně.
func (s *Scanner) Abs(rel string) string { return s.abs(rel) }

// TargetPath vrátí cestu výsledku převodu: stejný název s příponou .mp4.
func TargetPath(rel string) string {
	return strings.TrimSuffix(rel, path.Ext(rel)) + ".mp4"
}

// ExtractedSub je titulková stopa vyjmutá převodem do souboru (ASS, PGS .sup).
type ExtractedSub struct {
	File     string // absolutní cesta v pracovní složce
	Language string // ISO 639-1 nebo prázdné
	Forced   bool
}

// ReplaceRequest popisuje výměnu souboru za výsledek převodu.
type ReplaceRequest struct {
	MediaID uuid.UUID
	// SourcePath, SourceSize a SourceMtime jsou zdroj podle úlohy; výměna
	// se při jakékoli změně zastaví.
	SourcePath  string
	SourceSize  int64
	SourceMtime *int64
	// Output je výsledek převodu v pracovní složce (absolutní cesta).
	Output string
	// Probe je ffprobe výsledku (zjištěný při kontrole).
	Probe *storage.Probe
	// Extracted jsou vyjmuté titulky (ASS, .sup), které se položí vedle videa.
	Extracted []ExtractedSub
	// EmbedSubs jsou externí titulky (relativní cesty), které převod vložil
	// do výsledku – přesunou se k originálu do .originals.
	EmbedSubs []string
	// Journal zapíše deník přesunů (úloha → swapping) dřív, než se na disku
	// cokoli pohne. Chyba výměnu zastaví.
	Journal func(moves []storage.FileMove, target, backup string) error
	// Commit zapíše nový stav souboru do knihovny (storage.SwapMedia).
	// Chyba vrátí přesuny zpět.
	Commit func(in storage.SaveMediaInput, backupSize int64) error
}

// ReplaceFile vymění soubor knihovny za výsledek převodu: originál a vložené
// externí titulky přesune do .originals, výsledek na místo a vyjmuté ASS
// vedle něj, a stávající řádek v knihovně přepíše na nový soubor. Celé pod
// zámkem skeneru; při chybě se přesuny vrátí. Po pádu uprostřed vrátí
// přesuny RollBack podle deníku.
func (s *Scanner) ReplaceFile(ctx context.Context, req ReplaceRequest) error {
	s.ingest.Lock()
	defer s.ingest.Unlock()

	rec, err := s.store.MediaByID(ctx, req.MediaID)
	if err != nil {
		return err
	}
	if rec.FilePath != req.SourcePath {
		return fmt.Errorf("%w: knihovna ho vede jako %s", ErrSourceChanged, rec.FilePath)
	}
	info, err := os.Stat(s.abs(req.SourcePath))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSourceChanged, err)
	}
	if info.Size() != req.SourceSize || (req.SourceMtime != nil && info.ModTime().Unix() != *req.SourceMtime) {
		return fmt.Errorf("%w: jiná velikost nebo čas změny", ErrSourceChanged)
	}
	if err := s.Writable(req.SourcePath); err != nil {
		return err
	}
	out, err := os.Stat(req.Output)
	if err != nil {
		return fmt.Errorf("výsledek převodu: %w", err)
	}

	target := TargetPath(req.SourcePath)
	if target != req.SourcePath {
		if _, err := os.Lstat(s.abs(target)); err == nil {
			return fmt.Errorf("%w: %s", ErrTargetExists, target)
		}
	}
	top, rest, ok := strings.Cut(req.SourcePath, "/")
	if !ok {
		return ErrSourceChanged
	}
	backup := s.freeName(path.Join(top, OriginalsDir, rest))
	backupSize := info.Size()

	moves := []storage.FileMove{{From: req.SourcePath, To: backup, Kind: "original"}}
	taken := map[string]bool{backup: true}
	for _, sub := range req.EmbedSubs {
		if _, err := os.Lstat(s.abs(sub)); err != nil {
			continue // titulky mezitím zmizely – nic k zálohování
		}
		to := s.freeName(path.Join(path.Dir(backup), path.Base(sub)))
		for taken[to] {
			to = strings.TrimSuffix(to, path.Ext(to)) + "_" + path.Ext(to)
		}
		taken[to] = true
		if fi, err := os.Stat(s.abs(sub)); err == nil {
			backupSize += fi.Size()
		}
		moves = append(moves, storage.FileMove{From: sub, To: to, Kind: "subtitle"})
	}
	workRel := s.rel(req.Output)
	moves = append(moves, storage.FileMove{From: workRel, To: target, Kind: "output"})
	stem := strings.TrimSuffix(target, path.Ext(target))
	for _, x := range req.Extracted {
		name := stem
		if x.Language != "" {
			name += "." + x.Language
		}
		if x.Forced {
			name += ".forced"
		}
		ext := strings.ToLower(filepath.Ext(x.File)) // .ass nebo .sup
		to := name + ext
		for n := 2; taken[to] || exists(s.abs(to)); n++ {
			to = fmt.Sprintf("%s.%d%s", name, n, ext)
		}
		taken[to] = true
		moves = append(moves, storage.FileMove{From: s.rel(x.File), To: to, Kind: "extracted"})
	}

	if err := os.MkdirAll(filepath.Dir(s.abs(backup)), 0o755); err != nil {
		return fmt.Errorf("složka originálů: %w", err)
	}
	if err := req.Journal(moves, target, backup); err != nil {
		return err
	}
	done, err := s.applyMoves(moves)
	if err != nil {
		return s.undo(done, err)
	}

	in := storage.SaveMediaInput{
		FilePath:  target,
		SizeBytes: out.Size(),
		ModTime:   out.ModTime().UTC().Truncate(time.Second),
		Probe:     req.Probe,
		Subtitles: s.subtitlesFor(s.abs(target)),
	}
	if err := req.Commit(in, backupSize); err != nil {
		return s.undo(done, err)
	}
	s.log.Info("soubor nahrazen převedeným", "z", req.SourcePath, "na", target, "originál", backup)
	return nil
}

// RestoreRequest popisuje návrat originálu na místo výsledku převodu.
type RestoreRequest struct {
	MediaID *uuid.UUID
	// Current je výsledek převodu v knihovně, Moves deník původní výměny.
	Current string
	Moves   []storage.FileMove
	// Journal a Commit jako u ReplaceRequest; Commit dostane nil, když
	// soubor v knihovně už není (řádek smazaný) – originál pak založí skener.
	Journal func(moves []storage.FileMove) error
	Commit  func(in *storage.SaveMediaInput) error
}

// RestoreFile vrátí originál z .originals na jeho místo: výsledek převodu
// a vyjmuté titulky přesune do koše knihovny, originál a titulky zpět,
// a řádek v knihovně přepíše na originál (ID zůstává).
func (s *Scanner) RestoreFile(ctx context.Context, req RestoreRequest) error {
	s.ingest.Lock()
	defer s.ingest.Unlock()

	var original string
	for _, m := range req.Moves {
		if m.Kind == "original" {
			original = m.From
		}
	}
	if original == "" {
		return fmt.Errorf("%w: deník neobsahuje originál", ErrUnclear)
	}
	if req.MediaID != nil {
		rec, err := s.store.MediaByID(ctx, *req.MediaID)
		if err == nil && rec.FilePath != req.Current {
			return fmt.Errorf("%w: knihovna vede soubor jako %s", ErrSourceChanged, rec.FilePath)
		}
	}
	if err := s.Writable(req.Current); err != nil {
		return err
	}

	var moves []storage.FileMove
	toTrash := func(rel string) {
		if !exists(s.abs(rel)) {
			return
		}
		top, rest, _ := strings.Cut(rel, "/")
		to := s.freeName(path.Join(top, TrashDir, rest))
		moves = append(moves, storage.FileMove{From: rel, To: to, Kind: MoveRestore})
	}
	toTrash(req.Current)
	for _, m := range req.Moves {
		if m.Kind == "extracted" {
			toTrash(m.To)
		}
	}
	for _, m := range req.Moves {
		if m.Kind != "original" && m.Kind != "subtitle" {
			continue
		}
		if !exists(s.abs(m.To)) {
			if m.Kind == "original" {
				return fmt.Errorf("%w: originál %s chybí", ErrUnclear, m.To)
			}
			continue
		}
		if exists(s.abs(m.From)) && m.From != req.Current {
			return fmt.Errorf("%w: %s", ErrTargetExists, m.From)
		}
		moves = append(moves, storage.FileMove{From: m.To, To: m.From, Kind: MoveRestore})
	}
	for _, m := range moves {
		if err := os.MkdirAll(filepath.Dir(s.abs(m.To)), 0o755); err != nil {
			return err
		}
	}
	if err := req.Journal(moves); err != nil {
		return err
	}
	done, err := s.applyMoves(moves)
	if err != nil {
		return s.undo(done, err)
	}

	var in *storage.SaveMediaInput
	if req.MediaID != nil {
		if _, err := s.store.MediaByID(ctx, *req.MediaID); err == nil {
			info, err := os.Stat(s.abs(original))
			if err != nil {
				return s.undo(done, err)
			}
			in = &storage.SaveMediaInput{
				FilePath:  original,
				SizeBytes: info.Size(),
				ModTime:   info.ModTime().UTC().Truncate(time.Second),
				Subtitles: s.subtitlesFor(s.abs(original)),
			}
			if s.ffprobe != "" {
				in.Probe = Probe(ctx, s.ffprobe, s.abs(original))
			}
		}
	}
	if err := req.Commit(in); err != nil {
		return s.undo(done, err)
	}
	s.log.Info("originál obnoven", "soubor", original)
	return nil
}

// applyMoves provede přesuny v pořadí; vrátí provedené.
func (s *Scanner) applyMoves(moves []storage.FileMove) ([]storage.FileMove, error) {
	var done []storage.FileMove
	for _, m := range moves {
		if err := os.Rename(s.abs(m.From), s.abs(m.To)); err != nil {
			return done, fmt.Errorf("přesun %s → %s: %w", m.From, m.To, err)
		}
		done = append(done, m)
	}
	return done, nil
}

// undo vrátí provedené přesuny v opačném pořadí a vrátí původní chybu
// (doplněnou o chybu návratu, kdyby nějaký selhal).
func (s *Scanner) undo(done []storage.FileMove, cause error) error {
	for i := len(done) - 1; i >= 0; i-- {
		m := done[i]
		if err := os.Rename(s.abs(m.To), s.abs(m.From)); err != nil {
			s.log.Error("návrat přesunu selhal", "z", m.To, "do", m.From, "err", err)
			return fmt.Errorf("%w; návrat %s → %s selhal: %v (%w)", cause, m.To, m.From, err, ErrUnclear)
		}
	}
	return cause
}

// RollBack vrátí přesuny přerušené výměny nebo obnovy (deník úlohy) – volá
// se po startu serveru dřív, než skener projde knihovnu. Přesun, který se
// stal (cíl je, zdroj ne), se vrátí; neprovedený se přeskočí. Když jsou
// obě cesty, nebo žádná, vrátí ErrUnclear a nic dalšího nemění.
func (s *Scanner) RollBack(moves []storage.FileMove) error {
	s.ingest.Lock()
	defer s.ingest.Unlock()
	for i := len(moves) - 1; i >= 0; i-- {
		m := moves[i]
		from, to := exists(s.abs(m.From)), exists(s.abs(m.To))
		switch {
		case to && !from:
			if err := os.Rename(s.abs(m.To), s.abs(m.From)); err != nil {
				return fmt.Errorf("%w: návrat %s → %s: %v", ErrUnclear, m.To, m.From, err)
			}
		case from && !to:
			// nepřesunuto
		default:
			return fmt.Errorf("%w: %s / %s", ErrUnclear, m.From, m.To)
		}
	}
	return nil
}

// RemoveOriginals smaže soubory originálů (jen uvnitř složek .originals).
func (s *Scanner) RemoveOriginals(rels []string) error {
	for _, rel := range rels {
		parts := strings.Split(rel, "/")
		if len(parts) < 3 || parts[1] != OriginalsDir || slicesContainsDots(parts) {
			return fmt.Errorf("%s: není v %s", rel, OriginalsDir)
		}
	}
	for _, rel := range rels {
		if err := os.Remove(s.abs(rel)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func slicesContainsDots(parts []string) bool {
	for _, p := range parts {
		if p == ".." || p == "." || p == "" {
			return true
		}
	}
	return false
}

func exists(abs string) bool {
	_, err := os.Lstat(abs)
	return err == nil
}
