package transcode

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestMKVWebVTTTracks(t *testing.T) {
	tracks := el(mkvTracks,
		el(mkvTrackEntry, elU(mkvTrackNumber, 1), elU(mkvTrackType, 1), elS(mkvCodecID, "V_MPEG4/ISO/AVC"),
			el(mkvCodecPrivate, fixturePrivate(t, "h264_aac_srt_chapters.mkv", "V_MPEG4/ISO/AVC")), elU(mkvDefaultDur, 41708333), el(mkvVideo, elU(mkvPixelWidth, 640), elU(mkvPixelHeight, 360))),
		el(mkvTrackEntry, elU(mkvTrackNumber, 2), elU(mkvTrackType, 0x11), elS(mkvCodecID, "S_TEXT/WEBVTT")),
		el(mkvTrackEntry, elU(mkvTrackNumber, 3), elU(mkvTrackType, 0x11), elS(mkvCodecID, "D_WEBVTT/SUBTITLES")),
		el(mkvTrackEntry, elU(mkvTrackNumber, 4), elU(mkvTrackType, 0x11), elS(mkvCodecID, "S_TEXT/UTF8")))
	info := el(mkvInfo, elU(mkvTimecodeScl, 1000000), elF(mkvDuration, 5000))
	file := append(el(mkvEBML, elS(mkvDocType, "matroska")), elUnknown(mkvSegment, info, tracks, el(mkvCluster, make([]byte, 1024)))...)
	got, err := ProbeSource(t.Context(), bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Streams) != 3 || got.Streams[1].Index != 2 || got.Streams[1].Codec != "webvtt" || got.Streams[2].Index != 3 || got.Streams[2].Codec != "subrip" {
		t.Fatalf("tracks: %+v", got.Streams)
	}
	header := ReadMatroskaTracks(t.Context(), bytes.NewReader(file), int64(len(file)))
	partial := core.MediaInfo{Container: "mkv", Duration: time.Second, Streams: []core.StreamInfo{
		got.Streams[0], {Index: 1, Type: "subtitle", Codec: "unknown"},
	}}
	CompleteMatroskaSubtitleTracks(&partial, header)
	if partial.StreamListIncomplete || len(partial.Streams) != 3 ||
		partial.Streams[1].Index != 2 || partial.Streams[1].Codec != "webvtt" ||
		partial.Streams[2].Index != 3 || partial.Streams[2].Codec != "subrip" {
		t.Fatalf("partial probe: %+v", partial)
	}
}

func TestFailedTextOutput(t *testing.T) {
	paths := map[int]string{3: "/tmp/with spaces/text-3-7.ass"}
	message := "Error binding an input stream\nError opening output file " + paths[3] + "."
	if i, ok := failedTextOutput(message, paths); !ok || i != 3 {
		t.Fatal("missing failed output")
	}
	for _, other := range []string{message + " No space left on device", "Error opening output file " + paths[3] + ".", "Error binding an input stream\nError opening output file /tmp/with spaces/text-3-6.ass."} {
		if _, ok := failedTextOutput(other, paths); ok {
			t.Fatal(other)
		}
	}
}

// Simulate a cached probe predating the native Matroska fix. Make one
// codec unknown without moving any EBML offsets, then use real FFmpeg.
func TestMKVUnreadableTextRetry(t *testing.T) {
	e := newRealEnv(t)
	e.gen(t, "mixed.mkv", 8, "-i", "../sessions/testdata/jellyfin-subtitles/tracks.mkv", "-map", "0:v", "-map", "1:a", "-map", "2:s:0", "-map", "2:s:0", "-map", "2:s:1", "-c:v", "libx264", "-preset", "ultrafast", "-g", "24", "-c:a", "aac", "-c:s", "srt", "-write_crc32", "0")
	ctx := t.Context()
	url := e.url("mixed.mkv")
	info, err := e.m.Probe(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.dir, "mixed.mkv")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parts := bytes.Split(data, []byte("S_TEXT/UTF8"))
	if len(parts) != 4 {
		t.Fatal("expected three subtitle tracks")
	}
	copy(data[len(parts[0])+len("S_TEXT/UTF8")+len(parts[1]):], "S_TEXT/XXXX")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	dec := core.Decision{Kind: core.DecisionRemux, VideoCopy: true, AudioCopy: true, Container: ContainerFMP4, AudioStream: 1, SubtitleStream: -1}
	hs, err := e.m.StartHLS(ctx, core.HLSRequest{SessionID: "mixed", ReleaseID: "fixture-mixed", InputURL: url, Info: *info, Decision: dec, TextSubtitleStreams: []int{2, 3, 4}})
	if err != nil {
		t.Fatal(err)
	}
	if len(fetch(t, hs, 0)) == 0 {
		t.Fatal("empty video segment")
	}
	s := hs.(*Session)
	if s.HasTextSubtitle(3) {
		t.Fatal("unreadable subtitle still advertised")
	}
	waitFor(t, "surviving subtitles", func() bool {
		for _, i := range []int{2, 4} {
			cues, err := s.TextSubtitleCues(i, 0, 20*time.Second)
			if !s.HasTextSubtitle(i) || err != nil || len(cues) == 0 {
				return false
			}
		}
		return true
	})
}
