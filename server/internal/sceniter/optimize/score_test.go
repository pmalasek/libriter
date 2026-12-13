package optimize

import (
	"testing"

	"mediater/internal/sceniter/stream"
)

func before(mode string, clients ...string) map[string]string {
	m := map[string]string{}
	for _, c := range ClientKeys() {
		m[c] = stream.ModeDirect
	}
	for _, c := range clients {
		m[c] = mode
	}
	return m
}

// Pořadí podle přínosu / ceny: rychlá úprava často převáděného souboru >
// převod obrazu nikdy nehraného souboru > jen úspora místa; zájem o titul
// skóre zvedne, soubor k ruční kontrole má nulu.
func TestScoreOrdersByBenefitPerCost(t *testing.T) {
	const dur = 2400.0
	remux := ComputeScore(ScoreInput{
		Plan: Plan{Action: ActionConvert, Priority: PriorityAudio, Video: VideoPlan{Op: OpCopy},
			Before: before(stream.ModeTranscodeAudio, "web", "androidtv")},
		Usage: Usage{AudioSeconds: 3600}, DurationSec: dur, SizeBytes: 3e9,
	})
	encode := ComputeScore(ScoreInput{
		Plan: Plan{Action: ActionConvert, Priority: PriorityTranscode, Video: VideoPlan{Op: OpEncode, Width: 1280, Height: 720},
			Before: before(stream.ModeTranscode, ClientKeys()...)},
		DurationSec: dur, SizeBytes: 3e9,
	})
	space := ComputeScore(ScoreInput{
		Plan: Plan{Action: ActionConvert, Priority: PrioritySpace, Video: VideoPlan{Op: OpEncode, Width: 1280, Height: 720},
			Before: before(stream.ModeDirect)},
		DurationSec: dur, SizeBytes: 8e9,
	})
	if !(remux.Value > encode.Value && encode.Value > space.Value && space.Value > 0) {
		t.Fatalf("pořadí: přebalení %+v, kódování %+v, místo %+v", remux, encode, space)
	}
	wanted := ComputeScore(ScoreInput{
		Plan: Plan{Action: ActionConvert, Priority: PriorityTranscode, Video: VideoPlan{Op: OpEncode, Width: 1280, Height: 720},
			Before: before(stream.ModeTranscode, ClientKeys()...)},
		Interest: Interest{InProgress: true}, DurationSec: dur, SizeBytes: 3e9,
	})
	if wanted.Value <= encode.Value || wanted.Factors[0] != "in_progress" {
		t.Fatalf("rozkoukaný titul: %+v proti %+v", wanted, encode)
	}
	if s := ComputeScore(ScoreInput{Plan: Plan{Action: ActionReview}}); s.Value != 0 {
		t.Fatalf("ruční kontrola: %+v", s)
	}
	// Změřená rychlost mění cenu: pomalejší kódování = nižší skóre.
	slow := ComputeScore(ScoreInput{
		Plan: Plan{Action: ActionConvert, Priority: PriorityTranscode, Video: VideoPlan{Op: OpEncode, Width: 1280, Height: 720},
			Before: before(stream.ModeTranscode, ClientKeys()...)},
		DurationSec: dur, SizeBytes: 3e9, Speeds: Speeds{Encode: 0.5, Copy: 40},
	})
	if slow.Value >= encode.Value || slow.Cost <= encode.Cost {
		t.Fatalf("pomalé kódování: %+v proti %+v", slow, encode)
	}
}
