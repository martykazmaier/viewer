package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"strings"
	"time"
)

var audioExts = map[string]bool{
	".mp3": true, ".mp2": true, ".mpa": true, ".wav": true, ".flac": true,
	".ogg": true, ".oga": true, ".opus": true, ".m4a": true, ".m4b": true,
	".aac": true, ".wma": true, ".aiff": true, ".aif": true, ".aifc": true,
	".ape": true, ".wv": true, ".ac3": true, ".dts": true, ".weba": true,
	".amr": true, ".caf": true, ".spx": true,
}

func isAudio(name string, h []byte) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if audioExts[ext] {
		return true
	}
	switch {
	case bytes.HasPrefix(h, []byte("ID3")), bytes.HasPrefix(h, []byte("fLaC")), bytes.HasPrefix(h, []byte("OggS")):
		return ext != ".ogv"
	case len(h) >= 12 && string(h[:4]) == "RIFF" && string(h[8:12]) == "WAVE":
		return true
	case len(h) >= 12 && string(h[:4]) == "FORM" && (string(h[8:12]) == "AIFF" || string(h[8:12]) == "AIFC"):
		return true
	case len(h) >= 12 && string(h[4:8]) == "ftyp":
		switch string(h[8:12]) {
		case "M4A ", "M4B ", "M4P ":
			return true
		}
	}
	return false
}

func (s *Session) audioView(name string, r io.ReaderAt, size int64) {
	ff := s.findFFmpeg()
	if ff == "" {
		s.message(safeText(name), "Audio playback needs ffmpeg. Put ffmpeg.exe beside viewer.exe, add it to PATH, or use -F<path>.")
		return
	}
	file, cleanup, err := s.materializeFile(name, r, size)
	if err != nil {
		s.message(safeText(name), "Cannot open audio: "+err.Error())
		return
	}
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Cls()
	var vi videoInfo
	if !s.busy("Reading audio", func() { vi, err = probeMedia(ctx, ff, file) }) {
		return
	}
	if err != nil || vi.acodec == "" {
		if err == nil {
			err = fmt.Errorf("no audio stream was found")
		}
		s.message(safeText(name), "Cannot play audio: "+err.Error())
		return
	}
	s.audioPlay(name, ff, file, vi)
}

func (s *Session) audioPlay(name, ff, file string, vi videoInfo) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	local := s.Local && localAudio
	var encs []audioEnc
	switch {
	case local:
		for _, e := range audioEncoders {
			if e.name == "WAV" {
				encs = []audioEnc{e}
				break
			}
		}
	case s.detectAudio():
		for _, e := range audioEncoders {
			if s.audioFormatOK(e.major, e.sub) {
				encs = append(encs, e)
			}
		}
	}
	if len(encs) == 0 {
		s.message(safeText(name), "Audio playback needs a terminal with SyncTERM BBS audio (SyncTERM, IcyTERM, RGTerm), or Windows local mode.")
		return
	}

	s.detectGraphics()
	useSixel := s.sixel
	bw, bh, _, _ := s.pixelArea()
	var cover image.Image
	if !s.busy("Loading artwork", func() { cover, _ = grabFrame(ctx, ff, file, 0, bw, bh) }) {
		return
	}

	step := max(vi.duration/16, 10)
	clamp := func(t float64) float64 {
		if vi.duration > 0 {
			t = min(t, max(vi.duration-0.1, 0))
		}
		return max(t, 0)
	}
	pos, paused, ended := 0.0, false, false
	soundKind, soundNote, shown := "", "", ""
	playing := false
	halt := func() {
		if !playing {
			return
		}
		if local {
			stopSound()
		} else {
			s.stopSound()
		}
		playing = false
	}
	defer halt()

	paint := func() {
		s.Cls()
		if cover != nil {
			var ok bool
			if useSixel {
				ok, shown = s.drawSixel(cover, true)
			} else {
				ok, shown = s.drawBlocks(cover, true)
			}
			if !ok {
				shown = "interrupted"
			}
			return
		}
		s.GotoXY(2, max(s.H/2-2, 2))
		s.Color(15, 0)
		s.Print(fit(safeText(name), s.W-3))
		s.GotoXY(2, max(s.H/2-1, 3))
		s.Color(7, 0)
		s.Print(fit(fmt.Sprintf("%s  %s", strings.ToUpper(vi.acodec), fmtDur(vi.duration)), s.W-3))
	}
	bar := func(t float64, state string) {
		if cover == nil {
			row := max(s.H/2+1, 4)
			s.GotoXY(2, row)
			s.Color(14, 0)
			s.Print(fit(fmt.Sprintf("%s  %s / %s", state, fmtDur(t), fmtDur(vi.duration)), s.W-3))
			s.ClrEol()
			w := max(s.W-4, 8)
			fill := 0
			if vi.duration > 0 {
				fill = min(int(t/vi.duration*float64(w)+0.5), w)
			}
			s.GotoXY(2, row+1)
			s.Color(10, 0)
			s.Print(strings.Repeat("\xDB", fill) + strings.Repeat("\xB0", w-fill))
		}
		left := fmt.Sprintf(" %s/%s %s  %s", fmtDur(t), fmtDur(vi.duration), state, safeText(name))
		right := "P=Pause <-/->=Seek I=Info Q=Quit "
		s.Bar(s.H, fit(left, max(s.W-2-len(right), 0)), right, 15, 1)
		s.flush()
	}
	info := func() {
		s.audioInfo(name, ff, vi, local, soundKind, soundNote, cover, shown)
		paint()
	}

	paint()
	for {
		if paused {
			state := "Paused"
			if ended {
				state = "End"
			}
			bar(pos, state)
			switch k := s.waitKey(); k {
			case 'p', 'P', ' ':
				if ended {
					pos = 0
				}
				paused, ended = false, false
			case kLeft:
				pos, ended = clamp(pos-step), false
			case kRight:
				pos, ended = clamp(pos+step), false
			case kHome:
				pos, ended = 0, false
			case kEnd:
				pos, ended = clamp(vi.duration), false
			case 'm', 'M':
				useSixel = !useSixel
				paint()
			case 'r', 'R':
				paint()
			case 'i', 'I':
				info()
			case kEnter, kEsc, 'q', 'Q':
				return
			}
			continue
		}

		segStart := pos
		segEnd := segStart + segmentLen
		if vi.duration > 0 {
			segEnd = min(segEnd, vi.duration)
		}
		if vi.duration > 0 && segStart >= vi.duration-0.05 {
			pos, paused, ended = clamp(vi.duration), true, true
			continue
		}
		segCtx, segCancel := context.WithCancel(ctx)
		sound := extractSound(segCtx, ff, file, segStart, encs)
		if !s.busy("Preparing sound", func() { <-sound.done }) {
			segCancel()
			return
		}
		if sound.err != nil || len(sound.data) == 0 {
			segCancel()
			if sound.err != nil {
				soundNote = sound.err.Error()
			}
			if pos == 0 {
				s.message(safeText(name), "Cannot play audio: "+orDefault(soundNote, "ffmpeg produced no sound"))
				return
			}
			paused, ended = true, true
			continue
		}
		soundKind = sound.kind
		halt()
		if local {
			playSoundMem(sound.data)
		} else {
			s.sendSound(sound)
			s.playSound()
		}
		playing = true
		clock, base := time.Now(), segStart
		now := func() float64 { return base + time.Since(clock).Seconds() }
		var lastBar time.Time
	play:
		for {
			t := now()
			if t >= segEnd {
				pos = segEnd
				if vi.duration > 0 && segEnd >= vi.duration-0.05 {
					pos, paused, ended = clamp(vi.duration), true, true
				}
				break
			}
			if time.Since(lastBar) >= 250*time.Millisecond {
				bar(t, "Playing")
				lastBar = time.Now()
			}
			switch k := s.waitKeyUntil(time.Now().Add(250*time.Millisecond), nil); k {
			case 'p', 'P', ' ':
				pos, paused = clamp(now()), true
				break play
			case kLeft:
				pos = clamp(now() - step)
				break play
			case kRight:
				pos = clamp(now() + step)
				break play
			case kHome:
				pos = 0
				break play
			case 'm', 'M':
				useSixel = !useSixel
				paint()
				lastBar = time.Time{}
			case 'r', 'R':
				paint()
				lastBar = time.Time{}
			case 'i', 'I':
				pos, paused = clamp(now()), true
				segCancel()
				halt()
				info()
				break play
			case kEnter, kEsc, 'q', 'Q':
				segCancel()
				return
			}
		}
		segCancel()
		halt()
	}
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func (s *Session) audioInfo(name, ff string, vi videoInfo, local bool, kind, note string, cover image.Image, shown string) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "File:     %s\n", safeText(name))
	fmt.Fprintf(&sb, "Length:   %s\n", fmtDur(vi.duration))
	fmt.Fprintf(&sb, "Audio:    %s\n", vi.acodec)
	if cover != nil {
		b := cover.Bounds()
		fmt.Fprintf(&sb, "Artwork:  %dx%d %s\n", b.Dx(), b.Dy(), shown)
	}
	switch {
	case note != "":
		fmt.Fprintf(&sb, "Sound:    %s\n", note)
	case local:
		fmt.Fprintf(&sb, "Sound:    %s, Windows sound card, %d seconds at a time\n", kind, segmentLen)
	default:
		fmt.Fprintf(&sb, "Sound:    %s, sent %d seconds at a time\n", kind, segmentLen)
	}
	fmt.Fprintf(&sb, "ffmpeg:   %s\n\n", ff)
	sb.WriteString("Keys:     P/Space=Pause Left/Right=Seek Home\n")
	sb.WriteString("          M=Sixel/ANSI R=Redraw Q=Quit")
	s.message("Audio", sb.String())
}
