package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func init() {
	api.DisableConfigDir()
}

func isPDF(name string, h []byte) bool {
	if strings.ToLower(filepath.Ext(name)) == ".pdf" {
		return true
	}
	return bytes.Contains(h[:min(len(h), 1024)], []byte("%PDF-"))
}

func pdfSeek(r io.ReaderAt, size int64) io.ReadSeeker {
	if rs, ok := r.(io.ReadSeeker); ok {
		rs.Seek(0, io.SeekStart)
		return rs
	}
	return io.NewSectionReader(r, 0, size)
}

type pdfTool struct {
	kind string // pdftoppm, mutool, gs, magick
	path string
}

func (s *Session) toolDirs() []string {
	var dirs []string
	if s.FFmpeg != "" {
		if st, err := os.Stat(s.FFmpeg); err == nil && st.IsDir() {
			dirs = append(dirs, s.FFmpeg)
		} else {
			dirs = append(dirs, filepath.Dir(s.FFmpeg))
		}
	}
	if self, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(self))
	}
	return dirs
}

func lookToolIn(dirs []string, names ...string) string {
	for _, dir := range dirs {
		for _, n := range names {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func (s *Session) findPDFTool() pdfTool {
	dirs := s.toolDirs()
	win := runtime.GOOS == "windows"
	if p := lookToolIn(dirs, pick(win, "pdftoppm.exe", "pdftoppm")); p != "" {
		return pdfTool{"pdftoppm", p}
	}
	if p := lookToolIn(dirs, pick(win, "mutool.exe", "mutool")); p != "" {
		return pdfTool{"mutool", p}
	}
	if p := lookToolIn(dirs, pick(win, "gswin32c.exe", "gs"), pick(win, "gswin64c.exe", "gs"), pick(win, "gs.exe", "gs")); p != "" {
		return pdfTool{"gs", p}
	}
	if p := lookToolIn(dirs, pick(win, "magick.exe", "magick")); p != "" {
		return pdfTool{"magick", p}
	}
	return pdfTool{}
}

func pick(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func pdfPageCount(r io.ReaderAt, size int64) (int, error) {
	n, err := api.PageCount(context.Background(), pdfSeek(r, size), nil)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, errors.New("this PDF has no pages")
	}
	return n, nil
}

func flattenWhite(img image.Image) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, b, img, b.Min, draw.Over)
	return dst
}

func decodePDFImage(data []byte, hint string) (image.Image, error) {
	format := imageFormat(data)
	if format == "" {
		switch strings.ToLower(hint) {
		case "jpg", "jpeg":
			format = "JPEG"
		case "png":
			format = "PNG"
		case "tif", "tiff":
			format = "TIFF"
		case "webp":
			format = "WebP"
		case "bmp":
			format = "BMP"
		}
	}
	if format == "" {
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return flattenWhite(img), nil
	}
	img, err := decodeImage(data, format)
	if err != nil {
		return nil, err
	}
	return flattenWhite(img), nil
}

func renderPDFPage(tool pdfTool, file string, page, maxEdge int) (image.Image, error) {
	if maxEdge < 80 {
		maxEdge = 80
	}
	dir, err := os.MkdirTemp("", "viewer-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "page.png")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	dpi := strconv.Itoa(min(max(maxEdge*72/612, 72), 144))
	var cmd *exec.Cmd
	switch tool.kind {
	case "pdftoppm":
		prefix := filepath.Join(dir, "page")
		cmd = exec.CommandContext(ctx, tool.path, "-png", "-r", dpi, "-f", strconv.Itoa(page), "-l", strconv.Itoa(page),
			"-singlefile", "-scale-to", strconv.Itoa(maxEdge), file, prefix)
		out = prefix + ".png"
	case "mutool":
		cmd = exec.CommandContext(ctx, tool.path, "draw", "-o", out, "-r", dpi, file, strconv.Itoa(page))
	case "gs":
		cmd = exec.CommandContext(ctx, tool.path, "-dSAFER", "-dBATCH", "-dNOPAUSE", "-dQUIET",
			"-sDEVICE=png16m", "-r"+dpi, "-dFirstPage="+strconv.Itoa(page), "-dLastPage="+strconv.Itoa(page),
			"-dPDFFitPage", "-g"+strconv.Itoa(maxEdge)+"x"+strconv.Itoa(maxEdge),
			"-sOutputFile="+out, file)
	case "magick":
		cmd = exec.CommandContext(ctx, tool.path, "-density", dpi, fmt.Sprintf("%s[%d]", file, page-1), "-resize", strconv.Itoa(maxEdge)+"x"+strconv.Itoa(maxEdge), out)
	default:
		return nil, errors.New("no PDF renderer")
	}
	if b, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(b))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("%s: %s", tool.kind, msg)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return decodePDFImage(data, "png")
}

func extractPDFPageImage(r io.ReaderAt, size int64, page int) (image.Image, error) {
	imgs, err := api.ExtractImagesRaw(context.Background(), pdfSeek(r, size), []string{strconv.Itoa(page)}, nil)
	if err != nil && len(imgs) == 0 {
		return nil, err
	}
	var best model.Image
	bestArea := 0
	for _, m := range imgs {
		for _, im := range m {
			area := im.Width * im.Height
			if area >= bestArea {
				best, bestArea = im, area
			}
		}
	}
	if best.Reader == nil {
		return nil, errors.New("no image on this page")
	}
	data, err := io.ReadAll(best.Reader)
	if err != nil || len(data) == 0 {
		return nil, errors.New("could not read the embedded image")
	}
	return decodePDFImage(data, best.FileType)
}

func extractPDFText(r io.ReaderAt, size int64) string {
	rd, err := pdf.NewReader(r, size)
	if err != nil {
		return ""
	}
	plain, err := rd.GetPlainText()
	if err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(plain, maxView))
	if err != nil && len(b) == 0 {
		return ""
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return ""
	}
	return utf8ToCP437(s)
}

func (s *Session) materializeFile(name string, r io.ReaderAt, size int64) (file string, cleanup func(), err error) {
	if f, ok := r.(*os.File); ok {
		return f.Name(), func() {}, nil
	}
	tmp, err := os.CreateTemp("", "viewer-*"+filepath.Ext(name))
	if err != nil {
		return "", nil, err
	}
	_, err = io.Copy(tmp, io.NewSectionReader(r, 0, size))
	tmp.Close()
	if err != nil {
		os.Remove(tmp.Name())
		return "", nil, err
	}
	return tmp.Name(), func() { os.Remove(tmp.Name()) }, nil
}

func (s *Session) pdfView(name string, r io.ReaderAt, size int64) {
	file, cleanup, err := s.materializeFile(name, r, size)
	if err != nil {
		s.message(safeText(name), "Cannot open PDF: "+err.Error())
		return
	}
	defer cleanup()
	f, err := os.Open(file)
	if err != nil {
		s.message(safeText(name), "Cannot open PDF: "+err.Error())
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	size = st.Size()

	s.Cls()
	var pages int
	if !s.busy("Reading PDF", func() { pages, err = pdfPageCount(f, size) }) {
		return
	}
	if err != nil {
		s.message(safeText(name), "Cannot read PDF: "+err.Error())
		return
	}

	tool := s.findPDFTool()
	bw, bh, _, _ := s.pixelArea()
	maxEdge := max(bw, bh)
	if maxEdge < 320 {
		maxEdge = 320
	}

	var how string
	tryPage := func(page int) (image.Image, error) {
		if tool.path != "" {
			img, err := renderPDFPage(tool, file, page, maxEdge)
			if err == nil {
				how = tool.kind
				return img, nil
			}
		}
		img, err := extractPDFPageImage(f, size, page)
		if err == nil {
			how = "embedded image"
			return img, nil
		}
		return nil, err
	}

	idx := 1
	var img image.Image
	if !s.busy("Rendering page 1", func() { img, err = tryPage(1) }) {
		return
	}
	if img == nil {
		var text string
		if !s.busy("Extracting text", func() { text = extractPDFText(f, size) }) {
			return
		}
		if text != "" {
			s.pager(name+" (PDF text)", textLines([]byte(text), s.W), "PDF")
			return
		}
		need := "Put pdftoppm.exe, mutool.exe or gswin32c.exe beside viewer.exe (or on PATH) to draw PDF pages."
		if tool.path != "" {
			need = err.Error()
		}
		s.message(safeText(name), "Cannot display this PDF as a picture. "+need)
		return
	}

	s.detectGraphics()
	useSixel := s.sixel
	shown := ""
	drawPage := func() {
		s.Cls()
		s.flush()
		var ok bool
		if useSixel {
			ok, shown = s.drawSixel(img, false)
		} else {
			ok, shown = s.drawBlocks(img, false)
		}
		if !ok {
			s.getKey(0)
			shown = "interrupted"
		}
	}
	load := func(page int) bool {
		page = min(max(page, 1), pages)
		if page == idx && img != nil {
			return true
		}
		var next image.Image
		var nerr error
		if !s.busy(fmt.Sprintf("Rendering page %d of %d", page, pages), func() { next, nerr = tryPage(page) }) {
			return false
		}
		if nerr != nil || next == nil {
			s.message(safeText(name), fmt.Sprintf("Cannot display page %d: %v", page, nerr))
			return true
		}
		idx, img = page, next
		return true
	}

	for {
		drawPage()
		for {
			mode := "Sixel"
			if useSixel {
				mode = "ANSI"
			}
			right := fmt.Sprintf("M=%s R=Redraw I=Info Q=Quit ", mode)
			if !useSixel {
				right = fmt.Sprintf("M=%s B=Baud:%s R=Redraw I=Info Q=Quit ", mode, baudLabel(s.Baud))
			}
			left := fmt.Sprintf(" %d/%d %s  %s [%s]", idx, pages, how, safeText(name), shown)
			s.Bar(s.H, fit(left, max(s.W-2-len(right), 0)), "<-/->=Page "+right, 15, 1)
			s.flush()
			k := s.waitKey()
			switch k {
			case 'b', 'B':
				if !useSixel {
					s.Baud = nextBaud(s.Baud)
				}
				continue
			case kLeft, kUp, kPgUp:
				if idx <= 1 {
					continue
				}
				if !load(idx - 1) {
					return
				}
			case kRight, kDown, kPgDn, ' ', 'n', 'N':
				if idx >= pages {
					continue
				}
				if !load(idx + 1) {
					return
				}
			case kHome:
				if !load(1) {
					return
				}
			case kEnd:
				if !load(pages) {
					return
				}
			case 'm', 'M':
				useSixel = !useSixel
			case 'r', 'R':
			case 'i', 'I':
				s.pdfInfo(name, size, pages, idx, how, tool, useSixel, img)
				continue
			case kEnter, kEsc, 'q', 'Q':
				return
			default:
				continue
			}
			break
		}
	}
}

func (s *Session) pdfInfo(name string, size int64, pages, page int, how string, tool pdfTool, sixel bool, img image.Image) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "File:     %s\n", safeText(name))
	fmt.Fprintf(&sb, "Format:   PDF, page %d of %d\n", page, pages)
	fmt.Fprintf(&sb, "Size:     %s bytes\n", fmtNum(size))
	if img != nil {
		b := img.Bounds()
		fmt.Fprintf(&sb, "Picture:  %dx%d pixels (%s)\n", b.Dx(), b.Dy(), how)
	}
	if tool.path != "" {
		fmt.Fprintf(&sb, "Renderer: %s, %s\n", tool.kind, tool.path)
	} else {
		sb.WriteString("Renderer: none found (using embedded images or text)\n")
	}
	bw, bh, cw, ch := s.pixelArea()
	fmt.Fprintf(&sb, "Screen:   %dx%d chars, %dx%d px cells, %dx%d px area\n", s.W, s.H, cw, ch, bw, bh)
	mode := "ANSI blocks"
	if sixel {
		mode = "Sixel"
	}
	fmt.Fprintf(&sb, "Showing:  %s", mode)
	s.message("PDF", sb.String())
}
