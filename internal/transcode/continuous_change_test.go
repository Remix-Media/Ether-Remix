package transcode

import (
	"errors"
	"io"
	"testing"
	"time"
)

// Lost media is skipped only as whole ticks of both streams: filler (a
// repeated picture with digital silence) arriving faster than real time.
// A picture-only gap keeps its sound; a still, silent programme playing at
// real time is kept.
func TestLiveFillSkipsOnlyBothStreamFillerBursts(t *testing.T) {
	picture := []byte{1, 2, 3}
	sound := []byte{9, 9, 9, 9}
	silence := make([]byte, 4)
	run := func(pcm []byte, step time.Duration) (kept int) {
		l := liveFill{fps: 30}
		at := time.Unix(0, 0)
		kept += len(l.next(RawFrame{Video: picture, PCM: sound}, at))
		for range 60 {
			at = at.Add(step)
			kept += len(l.next(RawFrame{Video: picture, PCM: pcm}, at))
		}
		kept += len(l.next(RawFrame{Video: []byte{4, 5, 6}, PCM: sound}, at.Add(step)))
		return kept
	}
	if kept := run(silence, time.Millisecond); kept != 2 {
		t.Fatalf("filler burst: kept %d ticks, want only the real ones", kept)
	}
	if kept := run(silence, time.Second/30); kept != 62 {
		t.Fatalf("real-time still and silent programme: kept %d of 62", kept)
	}
	if kept := run(sound, time.Millisecond); kept != 62 {
		t.Fatalf("picture-only gap dropped sound: kept %d of 62", kept)
	}
}

func TestLiveDecoderEOFRequiresRecentErrorsAndBacklog(t *testing.T) {
	for _, tc := range []struct {
		name           string
		errors, queued int
		watch, changed bool
	}{
		{"clean end", 0, liveAudioStarved, true, false},
		{"one damaged packet", 1, liveAudioStarved, true, false},
		{"no backlog", 4, 0, true, false},
		{"not live", 4, liveAudioStarved, false, false},
		{"decoder lost audio", 4, liveAudioStarved, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &continuousProcess{ctx: t.Context(), done: make(chan struct{}), stderr: newTailBuffer(24)}
			for range tc.errors {
				p.stderr.add("Error submitting packet to decoder: Invalid data")
			}
			close(p.done)
			audio := make(chan decoderBuffer)
			close(audio)
			video := make(chan decoderBuffer, tc.queued)
			for range tc.queued {
				video <- decoderBuffer{}
			}
			d := &continuousDecoder{}
			_, err := d.receive(p, audio, video, tc.watch, liveAudioStarved)
			if errors.Is(err, ErrInputChanged) != tc.changed || !tc.changed && !errors.Is(err, io.EOF) {
				t.Fatalf("unexpected end: %v", err)
			}
		})
	}
}
