package transcode

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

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
	if out, err := exec.CommandContext(t.Context(), ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=330:duration=2", "-i", metadata, "-map_metadata", "1", "-map_chapters", "1", "-c:a", "aac", "-y", file).CombinedOutput(); err != nil {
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
	if _, err = ProbeHeader(t.Context(), f, st.Size(), DefaultHeaderProbeBudget); err == nil {
		t.Fatal("video probe acceptance changed")
	}
	if _, err = ProbeAudioHeader(t.Context(), f, st.Size(), 8); err == nil {
		t.Fatal("probe exceeded tiny byte budget")
	}
}
