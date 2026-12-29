package transcode

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAudiobookProbeMediaHandlerAfterSampleTable(t *testing.T) {
	const budget = nativeHeadBytes + 1024
	const samples = 3000 // 64 seconds of AAC, with a 12 KiB size table
	mvhd := mkFullBox("mvhd", 0, 0, u32(0), u32(0), u32(1000), u32(64000))
	mdhd := mkFullBox("mdhd", 0, 0, u32(0), u32(0), u32(48000), u32(samples*1024))
	hdlr := mkFullBox("hdlr", 0, 0, u32(0), []byte("soun"), make([]byte, 12))
	stsd := mkFullBox("stsd", 0, 0, u32(1), audioEntry("mp4a", 2, 48000, esdsAAC(2)))
	stsz := mkFullBox("stsz", 0, 0, u32(0), u32(samples), bytes.Repeat(u32(96), samples))
	stts := mkFullBox("stts", 0, 0, u32(1), u32(samples), u32(1024))
	// A QuickTime data handler is not the media handler.
	dhlr := mkFullBox("hdlr", 0, 0, []byte("dhlrurl "), make([]byte, 12))
	stbl := mkBox("stbl", stsd, stsz, stts)
	minf := mkBox("minf", dhlr, stbl)
	chpl := mkBox("chpl", []byte{0, 0, 0, 0, 1}, u64(0), []byte("\x05Intro"))
	pack := func(boxes ...[]byte) []byte {
		return append(mkBox("mdat", make([]byte, samples*96)), mkBox("moov", boxes...)...)
	}
	makeBook := func(boxes ...[]byte) []byte {
		mdia := mkBox("mdia", append([][]byte{mdhd}, boxes...)...)
		return pack(mvhd, mkBox("trak", mdia), mkBox("udta", chpl))
	}
	probe := func(first, second []byte) int32 {
		t.Helper()
		book := makeBook(first, second)
		src := &metaCountingReader{r: bytes.NewReader(book)}
		info, err := ProbeAudioHeader(t.Context(), src, int64(len(book)), budget)
		if err != nil || len(info.Chapters) != 1 || info.Chapters[0].Title != "Intro" || info.Chapters[0].End != 64*time.Second {
			t.Fatalf("first box %s: chapters %+v, error %v", first[4:8], info, err)
		}
		return src.far.Load()
	}
	// Put moov entirely beyond the cached head. Reordering the boxes
	// must not require a second pass over remote ranges.
	want := probe(hdlr, minf)
	if got := probe(minf, hdlr); got != want {
		t.Fatalf("remote reads with late handler = %d, want %d", got, want)
	}

	// Reject ambiguous sample tables even if the second minf would be
	// parsed before a deferred first minf during bounded reconstruction.
	for name, boxes := range map[string][][]byte{
		"handler first":  {hdlr, minf, minf},
		"handler middle": {minf, hdlr, minf},
		"handler last":   {minf, minf, hdlr},
	} {
		t.Run(name, func(t *testing.T) {
			book := makeBook(boxes...)
			_, err := ProbeAudioHeader(t.Context(), bytes.NewReader(book), int64(len(book)), budget)
			if !errors.Is(err, ErrProbeIncomplete) || !strings.Contains(err.Error(), "multiple media information boxes") {
				t.Fatalf("duplicate minf accepted or wrong error: %v", err)
			}
		})
	}

	mdia := mkBox("mdia", mdhd, hdlr, minf)
	t.Run("separate tracks and user data", func(t *testing.T) {
		book := pack(mvhd, mkBox("trak", mdia), mkBox("trak", mdia),
			mkBox("udta", mkBox("meta", u32(0))), mkBox("udta", chpl, u32(0)))
		for _, limit := range []int{budget, len(book)} {
			info, err := ProbeAudioHeader(t.Context(), bytes.NewReader(book), int64(len(book)), limit)
			if err != nil || len(info.Streams) != 2 || len(info.Chapters) != 1 || info.Chapters[0].Title != "Intro" {
				t.Fatalf("tracks and chapters with budget %d: %+v %v", limit, info, err)
			}
		}
	})

	// Both probe paths must reject ambiguous metadata. A large AAC table
	// forces the bounded path to skip samples without hiding siblings.
	chap := mkBox("chap", u32(2))
	for name, book := range map[string][]byte{
		"mvhd":                pack(mvhd, mvhd, mkBox("trak", mdia)),
		"tkhd":                pack(mvhd, mkBox("trak", mkBox("tkhd"), mdia, mkBox("tkhd"))),
		"edts":                pack(mvhd, mkBox("trak", mkBox("edts"), mdia, mkBox("edts"))),
		"elst":                pack(mvhd, mkBox("trak", mdia, mkBox("edts", mkBox("elst"), mkBox("elst")))),
		"tref":                pack(mvhd, mkBox("trak", mkBox("tref"), mdia, mkBox("tref", chap))),
		"chap":                pack(mvhd, mkBox("trak", mdia, mkBox("tref", chap, chap)), mkBox("udta", chpl)),
		"mdia":                pack(mvhd, mkBox("trak", mdia, mdia)),
		"mdhd":                makeBook(mdhd, hdlr, minf),
		"hdlr":                makeBook(hdlr, minf, dhlr),
		"minf":                makeBook(hdlr, minf, minf),
		"stbl":                makeBook(hdlr, mkBox("minf", stbl, stbl)),
		"stsd":                makeBook(hdlr, mkBox("minf", mkBox("stbl", stsd, stsz, stts, stsd))),
		"stsz":                makeBook(hdlr, mkBox("minf", mkBox("stbl", stsd, stsz, stts, stsz))),
		"stts":                makeBook(hdlr, mkBox("minf", mkBox("stbl", stsd, stsz, stts, stts))),
		"chpl":                pack(mvhd, mkBox("trak", mdia), mkBox("udta", chpl, chpl)),
		"split chapter lists": pack(mvhd, mkBox("trak", mdia), mkBox("udta", chpl), mkBox("udta", chpl)),
	} {
		t.Run(name, func(t *testing.T) {
			for _, limit := range []int{budget, len(book)} {
				_, err := ProbeAudioHeader(t.Context(), bytes.NewReader(book), int64(len(book)), limit)
				if !errors.Is(err, ErrProbeIncomplete) || !strings.Contains(err.Error(), "multiple") {
					t.Errorf("duplicate %s with budget %d: %v", name, limit, err)
				}
			}
		})
	}
}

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
