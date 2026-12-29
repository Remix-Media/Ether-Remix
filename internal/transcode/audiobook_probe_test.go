package transcode

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestAudiobookProbeKeepsVideoSampleTables(t *testing.T) {
	data, err := os.ReadFile("testdata/nativeprobe/h264_aac_movtext_faststart.mp4")
	if err != nil {
		t.Fatal(err)
	}
	boxes, err := readBoxes(data, 0, len(data))
	if err != nil {
		t.Fatal(err)
	}
	// Force the bounded moov reader on a book with audio, video, text
	// and a Nero chapter starting at zero.
	const budget = nativeHeadBytes + 8192
	var book []byte
	for _, box := range boxes {
		if box.typ == "moov" {
			chpl := mkBox("chpl", []byte{0, 0, 0, 0, 1}, make([]byte, 8), []byte("\x05Intro"))
			book = append(book, mkBox("moov", mkBox("free", make([]byte, budget)), mkBox("udta", chpl), box.payload(data))...)
		} else {
			book = append(book, data[box.start:box.end]...)
		}
	}
	info, err := ProbeAudioHeader(t.Context(), bytes.NewReader(book), int64(len(book)), budget)
	if err != nil || len(info.Chapters) != 1 || info.Chapters[0].Title != "Intro" {
		t.Fatalf("bounded chapters with video: %+v %v", info, err)
	}
	for _, stream := range info.Streams {
		if stream.Type == "video" && stream.FrameRate > 0 && stream.BitrateKbps > 0 {
			return
		}
	}
	t.Fatalf("lost video timing or sample sizes: %+v", info.Streams)
}

func TestAudiobookProbeChaptersWithoutVideo(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dir := t.TempDir()
	metadata := filepath.Join(dir, "chapters.txt")
	file := filepath.Join(dir, "book.m4b")
	if err = os.WriteFile(metadata, []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=1000\ntitle=Français\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=1000\nEND=2000\ntitle=English\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=330:duration=70", "-i", metadata, "-map_metadata", "1", "-map_chapters", "1", "-c:a", "aac", "-y", file).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, _ := f.Stat()
	info, err := ProbeAudioHeader(t.Context(), f, st.Size(), DefaultHeaderProbeBudget)
	if err != nil || len(info.Chapters) != 2 {
		t.Fatalf("audio chapters: %+v %v", info, err)
	}
	if info.Chapters[0].Title != "Français" || info.Chapters[1].Start != time.Second {
		t.Fatalf("chapters: %+v", info.Chapters)
	}
	// Simulate the remaining budget of a long audiobook. The mdat
	// exceeds the cached head and its sample-size table exceeds 8 KiB.
	if st.Size() <= nativeHeadBytes+8192 {
		t.Fatal("fixture too short")
	}
	bounded, err := ProbeAudioHeader(t.Context(), f, st.Size(), nativeHeadBytes+8192)
	if err != nil || len(bounded.Chapters) != 2 || bounded.Chapters[1].Start != time.Second {
		t.Fatalf("chapters with oversized sample table: %+v %v", bounded, err)
	}
	if _, err = ProbeHeader(t.Context(), f, st.Size(), DefaultHeaderProbeBudget); err == nil {
		t.Fatal("video probe acceptance changed")
	}
	if _, err = ProbeAudioHeader(t.Context(), f, st.Size(), 8); err == nil {
		t.Fatal("probe exceeded tiny byte budget")
	}
}
