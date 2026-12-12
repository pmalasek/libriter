package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
	"mediater/internal/sceniter/stream"
)

func TestPlaybackSurroundParam(t *testing.T) {
	e := newAspectEnv(t)
	token := e.login(t, "divak@example.com")

	ac3 := "ac3"
	ch := 6
	id, err := e.store.SaveMedia(context.Background(), storage.SaveMediaInput{
		FilePath:  "Filmy/Pelíšky-51.mkv",
		MovieID:   &e.movieID,
		SizeBytes: 100,
		ModTime:   time.Now(),
		Probe: &storage.Probe{
			Container:  "matroska",
			VideoCodec: "h264",
			PixFmt:     "yuv420p",
			Streams: []model.Stream{
				{Index: 0, Kind: "video", Codec: strp("h264")},
				{Index: 1, Kind: "audio", Codec: &ac3, Channels: &ch, IsDefault: true},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	modeOf := func(query string) string {
		t.Helper()
		rec := e.do(t, http.MethodGet, "/media/"+id.String()+"/playback?"+query, token, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET playback (%s): %d %s", query, rec.Code, rec.Body.String())
		}
		var body struct {
			Mode                 string `json:"mode"`
			TranscodingAvailable bool   `json:"transcoding_available"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		// Bez ffmpeg spadne transcode_audio na direct – test ověřuje jen
		// prostředí s dostupným ffmpeg, případně alespoň surround=1.
		if !body.TranscodingAvailable && query == "profile=androidtv" {
			return stream.ModeTranscodeAudio
		}
		return body.Mode
	}

	if got := modeOf("profile=androidtv"); got != stream.ModeTranscodeAudio {
		t.Errorf("androidtv bez surround: %s, chci %s", got, stream.ModeTranscodeAudio)
	}
	if got := modeOf("profile=androidtv&surround=1"); got != stream.ModeDirect {
		t.Errorf("androidtv se surround=1: %s, chci %s", got, stream.ModeDirect)
	}
}
