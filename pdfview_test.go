package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestIsPDF(t *testing.T) {
	if !isPDF("doc.pdf", nil) || !isPDF("DOC.PDF", []byte("xx")) {
		t.Fatal(".pdf names should be recognised")
	}
	if !isPDF("x.bin", []byte("%PDF-1.7\n")) {
		t.Fatal("%PDF- header should be recognised")
	}
	if isPDF("notes.txt", []byte("Not a PDF file\r\n")) {
		t.Fatal("plain text should not be a PDF")
	}
}

func tinyPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func TestPDFPageCountAndImage(t *testing.T) {
	api.DisableConfigDir()
	var pdf bytes.Buffer
	if err := api.ImportImages(context.Background(), nil, &pdf, []io.Reader{bytes.NewReader(tinyPNG())}, nil, nil); err != nil {
		t.Fatal(err)
	}
	data := pdf.Bytes()
	r := bytes.NewReader(data)
	n, err := pdfPageCount(r, int64(len(data)))
	if err != nil || n != 1 {
		t.Fatalf("page count %d, %v", n, err)
	}
	img, err := extractPDFPageImage(bytes.NewReader(data), int64(len(data)), 1)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() < 4 || img.Bounds().Dy() < 4 {
		t.Fatalf("extracted image %v", img.Bounds())
	}
}
