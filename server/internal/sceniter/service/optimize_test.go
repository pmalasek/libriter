package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/storage"
)

// mediaWith založí film se souborem podle údajů z ffprobe.
func (e *env) mediaWith(t *testing.T, title, path string, p *storage.Probe) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id, err := e.store.EnsureMovie(ctx, storage.MovieKey{LibraryID: e.movieLib, SourceKey: "Filmy/" + title, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	mid, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: path, MovieID: &id, SizeBytes: 5000,
		ModTime: time.Now(), Probe: p, Subtitles: []storage.SubtitleFile{{FilePath: path + ".cs.srt", Language: "cs", Format: "srt"}}})
	if err != nil {
		t.Fatal(err)
	}
	return mid
}

func probeOf(container, codec string, w, h int, audio ...model.Stream) *storage.Probe {
	c := codec
	streams := append([]model.Stream{{Index: 0, Kind: "video", Codec: &c}}, audio...)
	return &storage.Probe{Container: container, VideoCodec: codec, PixFmt: "yuv420p", Width: w, Height: h,
		DurationSec: 3600, Streams: streams}
}

func aud(idx int, codec string, ch int) model.Stream {
	lang := "cs"
	return model.Stream{Index: idx, Kind: "audio", Codec: &codec, Channels: &ch, Language: &lang, IsDefault: idx == 1}
}

func TestOptimizationListAndProfiles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	o := NewOptimization(e.store)

	ok := e.mediaWith(t, "Hotový", "Filmy/hotovy.mp4", probeOf("mp4", "h264", 1280, 720, aud(1, "aac", 2)))
	xvid := e.mediaWith(t, "Xvid", "Filmy/xvid.avi", probeOf("avi", "mpeg4", 640, 272, aud(1, "ac3", 6)))
	big := e.mediaWith(t, "Velký", "Filmy/velky.mp4", probeOf("mp4", "h264", 1920, 1080, aud(1, "aac", 2)))

	list, err := o.List(ctx, OptimizeQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || list.Counts.Total != 3 || list.Counts.Action["convert"] != 2 || list.Counts.Action["none"] != 1 {
		t.Fatalf("seznam %d, počty %+v", list.Total, list.Counts)
	}
	// Převod obrazu, který server dělá za běhu, má přednost před úsporou místa.
	if list.Items[0].MediaID != xvid || list.Items[1].MediaID != big {
		t.Fatalf("pořadí %s, %s", list.Items[0].FilePath, list.Items[1].FilePath)
	}
	x := list.Items[0]
	if len(x.Audio) != 1 || x.Audio[0].Channels != 6 || !x.Surround || len(x.Subtitles) != 1 || !x.Subtitles[0].External {
		t.Fatalf("stopy %+v / %+v", x.Audio, x.Subtitles)
	}
	if len(x.Plan.Audio) != 2 || x.Plan.Audio[1].Codec != "ac3" || len(x.Plan.Subtitles) != 1 {
		t.Fatalf("plán %+v", x.Plan)
	}

	// Jen kompatibilita: velký soubor zmizí.
	list, err = o.List(ctx, OptimizeQuery{Goal: optimize.GoalCompat})
	if err != nil || list.Total != 1 {
		t.Fatalf("kompatibilita: %v, %d", err, list.Total)
	}
	// Přepis profilu knihovny (1080p) – velký soubor už vyhovuje.
	p := optimize.DefaultProfile(model.KindMovie)
	p.MaxWidth, p.MaxHeight = 1920, 1080
	if err := o.SaveProfile(ctx, model.KindMovie, &e.movieLib, nil, &p); err != nil {
		t.Fatal(err)
	}
	list, err = o.List(ctx, OptimizeQuery{Action: "all"})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range list.Items {
		if it.MediaID == big && it.Plan.Action != optimize.ActionNone {
			t.Fatalf("velký soubor podle profilu knihovny: %+v", it.Plan)
		}
		if it.MediaID == ok && it.Profile.MaxHeight != 1080 {
			t.Fatalf("profil %+v", it.Profile)
		}
	}
	// Neplatný profil a profil seriálu pro film se odmítnou.
	bad := p
	bad.CRF = 99
	if err := o.SaveProfile(ctx, model.KindMovie, nil, nil, &bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("neplatný profil: %v", err)
	}
	show := uuid.New()
	if err := o.SaveProfile(ctx, model.KindMovie, nil, &show, &p); !errors.Is(err, ErrInvalid) {
		t.Fatalf("seriál pro film: %v", err)
	}
	// Smazání přepisu vrátí výchozí profil.
	if err := o.SaveProfile(ctx, model.KindMovie, &e.movieLib, nil, nil); err != nil {
		t.Fatal(err)
	}
	profiles, err := o.ListProfiles(ctx)
	if err != nil || len(profiles.Overrides) != 0 || profiles.Defaults[model.KindEpisode].MaxHeight != 360 {
		t.Fatalf("profily %+v, %v", profiles, err)
	}

	// Filtr knihovny a stránkování.
	other := e.showLib
	if list, err := o.List(ctx, OptimizeQuery{LibraryID: &other}); err != nil || list.Total != 0 {
		t.Fatalf("jiná knihovna: %v %v", list, err)
	}
	if list, err := o.List(ctx, OptimizeQuery{PerPage: 1, Page: 2}); err != nil || len(list.Items) != 1 || list.Items[0].MediaID != big {
		t.Fatalf("2. stránka: %+v %v", list, err)
	}
	if list, err := o.List(ctx, OptimizeQuery{Operation: "encode", Search: "xvid"}); err != nil || list.Total != 1 {
		t.Fatalf("hledání: %v %v", list, err)
	}
}
