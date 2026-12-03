package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

const probeSample = `Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'clip.mp4':
  Duration: 00:02:05.48, start: 0.000000, bitrate: 2905 kb/s
  Stream #0:0[0x1](und): Video: h264 (High) (avc1 / 0x31637661), yuv420p(progressive), 1280x720 [SAR 1:1 DAR 16:9], 2770 kb/s, 25 fps, 25 tbr, 12800 tbn (default)
  Stream #0:1[0x2](und): Audio: aac (LC) (mp4a / 0x6134706D), 44100 Hz, mono, fltp, 69 kb/s (default)
At least one output file must be specified
`

func TestParseProbe(t *testing.T) {
	vi, err := parseProbe(probeSample)
	if err != nil {
		t.Fatal(err)
	}
	if vi.duration < 125.4 || vi.duration > 125.5 || vi.vcodec != "h264" || vi.w != 1280 || vi.h != 720 || vi.acodec != "aac" {
		t.Errorf("got %+v", vi)
	}
	mp3 := "  Duration: 00:03:00.00\n  Stream #0:0: Audio: mp3, 44100 Hz, stereo\n  Stream #0:1: Video: mjpeg (Baseline), yuvj420p, 500x500, 90k tbn (attached pic)\n"
	if _, err := parseProbe(mp3); err == nil {
		t.Error("an MP3 with cover art was accepted as video")
	}
	au := parseMedia(mp3)
	if au.acodec != "mp3" || au.vcodec != "" || au.duration != 180 {
		t.Errorf("audio probe %+v", au)
	}
	hevc := "  Duration: 00:24:11.14\n  Stream #0:0(jpn): Video: hevc (Main 10), yuv420p10le(tv, bt709, progressive), 1920x1080 [SAR 1:1 DAR 16:9], 23.98 fps, 23.98 tbr, 1k tbn (default)\n  Stream #0:1(jpn): Audio: aac (LC), 48000 Hz, stereo, fltp (default)\n"
	vi, err = parseProbe(hevc)
	if err != nil {
		t.Fatal(err)
	}
	if vi.vcodec != "hevc" || vi.w != 1920 || vi.h != 1080 || vi.acodec != "aac" {
		t.Errorf("hevc probe %+v", vi)
	}
}

func TestIsAudio(t *testing.T) {
	cases := []struct {
		name string
		head string
		want bool
	}{
		{"song.mp3", "", true},
		{"song.flac", "fLaC", true},
		{"song.ogg", "OggS", true},
		{"song.wav", "RIFF\x00\x00\x00\x00WAVEfmt ", true},
		{"song.m4a", "\x00\x00\x00\x20ftypM4A ", true},
		{"clip.mp4", "", false},
		{"movie.ogv", "OggS", false},
		{"x.bin", "RIFF\x00\x00\x00\x00AVI LIST", false},
		{"readme.txt", "hello", false},
	}
	for _, c := range cases {
		if got := isAudio(c.name, []byte(c.head)); got != c.want {
			t.Errorf("isAudio(%q, %q) = %v", c.name, c.head, got)
		}
	}
}

func TestDecodePPM(t *testing.T) {
	data := append([]byte("P6\n# comment\n2 1\n255\n"), 255, 0, 0, 0, 0, 255)
	img, err := decodePPM(data)
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := img.At(0, 0).RGBA(); r>>8 != 255 {
		t.Error("first pixel is not red")
	}
	if _, _, b, _ := img.At(1, 0).RGBA(); b>>8 != 255 {
		t.Error("second pixel is not blue")
	}
	if _, err := decodePPM(data[:len(data)-1]); err == nil {
		t.Error("truncated frame accepted")
	}
}

func TestDecodePPM16(t *testing.T) {
	data := append([]byte("P6\n2 1\n65535\n"),
		0xff, 0xff, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0xff, 0xff)
	img, err := decodePPM(data)
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := img.At(0, 0).RGBA(); r>>8 != 255 {
		t.Error("first pixel is not red")
	}
	if _, _, b, _ := img.At(1, 0).RGBA(); b>>8 != 255 {
		t.Error("second pixel is not blue")
	}
}

func TestIsVideo(t *testing.T) {
	cases := []struct {
		name string
		head string
		want bool
	}{
		{"clip.mp4", "", true},
		{"x.bin", "\x00\x00\x00\x20ftypisom", true},
		{"song.m4a", "\x00\x00\x00\x20ftypM4A ", false},
		{"photo.bin", "\x00\x00\x00\x20ftypheic", false},
		{"x.bin", "\x1a\x45\xdf\xa3", true},
		{"x.bin", "RIFF\x00\x00\x00\x00AVI LIST", true},
		{"x.bin", "RIFF\x00\x00\x00\x00WAVEfmt ", false},
		{"readme.txt", "hello", false},
		{"app.ts", "import x from 'y'", false},
		{"show.ts", "\x47\x40\x00\x10", true},
	}
	for _, c := range cases {
		if got := isVideo(c.name, []byte(c.head)); got != c.want {
			t.Errorf("isVideo(%q, %q) = %v", c.name, c.head, got)
		}
	}
}

func TestReadPPMStream(t *testing.T) {
	one := "P6\n2 1\n255\n\xff\x00\x00\x00\xff\x00"
	r := bufio.NewReader(strings.NewReader(one + one))
	for i := 0; i < 2; i++ {
		if img, err := readPPM(r); err != nil || img.Bounds().Dx() != 2 {
			t.Fatalf("frame %d: %v", i, err)
		}
	}
	if _, err := readPPM(r); err != io.EOF {
		t.Errorf("end of stream: %v, want io.EOF", err)
	}
}

// TestFFmpeg runs against a real ffmpeg when VIEWER_FFMPEG and VIEWER_VIDEO are set.
func TestFFmpeg(t *testing.T) {
	ff, file := os.Getenv("VIEWER_FFMPEG"), os.Getenv("VIEWER_VIDEO")
	if ff == "" || file == "" {
		t.Skip("set VIEWER_FFMPEG and VIEWER_VIDEO to run")
	}
	ctx := context.Background()
	vi, err := probeVideo(ctx, ff, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("probe: %+v", vi)
	img, err := grabFrame(ctx, ff, file, vi.duration/2, 640, 378)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() > 640 || b.Dy() > 378 || b.Dx() < 600 {
		t.Errorf("frame size %v", b)
	}
	n := 0
	for f := range streamFrames(ctx, ff, file, 5, 320, 200) {
		if want := 5 + float64(n)/playFPS; f.t != want {
			t.Fatalf("frame %d at %v, want %v", n, f.t, want)
		}
		n++
	}
	t.Logf("streamed %d frames from 5s", n)
	for _, e := range audioEncoders {
		c := extractSound(ctx, ff, file, 5, []audioEnc{e})
		<-c.done
		t.Logf("%s: %d bytes, err %v", e.name, len(c.data), c.err)
	}
}
