package scanner

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"
)

// ErrReprobeRunning: znovuprozkoumání už běží.
var ErrReprobeRunning = errors.New("znovuprozkoumání souborů už běží")

// ErrNoFFprobe: server nemá ffprobe.
var ErrNoFFprobe = errors.New("na serveru chybí ffprobe")

// reprobeBatch je počet souborů načtených naráz; po každé dávce se ohlásí
// změna (zneplatní se analýza optimalizace).
const reprobeBatch = 200

// reprobeWait je prodleva, po kterou znovuprozkoumání čeká na doběhnutí
// průchodu knihovnou.
var reprobeWait = 2 * time.Second

// ReprobeStatus je průběh znovuprozkoumání souborů se staršími údaji
// z ffprobe (probe_version < storage.CurrentProbeVersion).
type ReprobeStatus struct {
	Running bool `json:"running"`
	// Total: souborů ke znovuprozkoumání na začátku běhu.
	Total int `json:"total"`
	Done  int `json:"done"`
	// Failed: soubory, které nešlo uložit (chyba ffprobe se uloží k souboru
	// a počítá se mezi hotové).
	Failed     int        `json:"failed"`
	Cancelled  bool       `json:"cancelled"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type reprober struct {
	mu     sync.Mutex
	status ReprobeStatus
	cancel context.CancelFunc
}

// ReprobeStatus vrátí průběh znovuprozkoumání.
func (s *Scanner) ReprobeStatus() ReprobeStatus {
	s.reprobe.mu.Lock()
	defer s.reprobe.mu.Unlock()
	return s.reprobe.status
}

// Reprobe spustí na pozadí znovuprozkoumání souborů se staršími údaji.
// Běží soubor po souboru a ustoupí průchodu knihovnou; když už běží, vrátí
// ErrReprobeRunning.
func (s *Scanner) Reprobe() error {
	if s.ffprobe == "" {
		return ErrNoFFprobe
	}
	total, err := s.store.CountMediaNeedingReprobe(s.appCtx)
	if err != nil {
		return err
	}
	s.reprobe.mu.Lock()
	defer s.reprobe.mu.Unlock()
	if s.reprobe.status.Running {
		return ErrReprobeRunning
	}
	ctx, cancel := context.WithCancel(s.appCtx)
	now := time.Now()
	s.reprobe.status = ReprobeStatus{Running: true, Total: total, StartedAt: &now}
	s.reprobe.cancel = cancel
	go s.runReprobe(ctx)
	return nil
}

// CancelReprobe zastaví znovuprozkoumání po rozpracovaném souboru.
func (s *Scanner) CancelReprobe() {
	s.reprobe.mu.Lock()
	defer s.reprobe.mu.Unlock()
	if s.reprobe.status.Running && s.reprobe.cancel != nil {
		s.reprobe.status.Cancelled = true
		s.reprobe.cancel()
	}
}

// reprobeAfterScan spustí znovuprozkoumání po průchodu knihovnou, když
// zbývají soubory se staršími údaji (a nebylo ručně zastaveno).
func (s *Scanner) reprobeAfterScan() {
	st := s.ReprobeStatus()
	if s.ffprobe == "" || st.Running || st.Cancelled || s.appCtx.Err() != nil {
		return
	}
	n, err := s.store.CountMediaNeedingReprobe(s.appCtx)
	if err != nil || n == 0 {
		return
	}
	if err := s.Reprobe(); err == nil {
		s.log.Info("znovuprozkoumání souborů se staršími údaji", "souborů", n)
	}
}

func (s *Scanner) runReprobe(ctx context.Context) {
	defer func() {
		s.reprobe.mu.Lock()
		now := time.Now()
		s.reprobe.status.Running = false
		s.reprobe.status.FinishedAt = &now
		s.reprobe.cancel()
		st := s.reprobe.status
		s.reprobe.mu.Unlock()
		s.log.Info("znovuprozkoumání dokončeno", "hotovo", st.Done, "chyby", st.Failed, "zastaveno", st.Cancelled)
		if s.OnChange != nil {
			s.OnChange()
		}
	}()
	// Kurzor podle cesty: soubor, který nejde znovu prozkoumat (zmizel,
	// změnil se), se nevezme dokola.
	after := ""
	for {
		paths, err := s.store.MediaNeedingReprobe(ctx, after, reprobeBatch)
		if err != nil || len(paths) == 0 {
			return
		}
		for _, rel := range paths {
			after = rel
			if !s.waitForScan(ctx) {
				return
			}
			_, err := s.reprobeFile(ctx, rel)
			s.reprobe.mu.Lock()
			s.reprobe.status.Done++
			if err != nil {
				s.reprobe.status.Failed++
			}
			s.reprobe.mu.Unlock()
			if err != nil {
				s.log.Warn("znovuprozkoumání souboru selhalo", "soubor", rel, "err", err)
			}
		}
		if s.OnChange != nil {
			s.OnChange()
		}
	}
}

// waitForScan počká, než doběhne průchod knihovnou (ten má přednost).
func (s *Scanner) waitForScan(ctx context.Context) bool {
	for s.Status().Running {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(reprobeWait):
		}
	}
	return ctx.Err() == nil
}

// reprobeFile znovu prozkoumá jeden soubor stejnou cestou jako průchod
// (zařazení k filmu či dílu zůstává, změněný soubor se zpracuje celý).
func (s *Scanner) reprobeFile(ctx context.Context, rel string) (bool, error) {
	lib, err := s.libraryFor(ctx, rel)
	if err != nil || lib == nil {
		return false, err
	}
	return s.processFile(ctx, lib, filepath.Join(s.root, filepath.FromSlash(rel)), true)
}
