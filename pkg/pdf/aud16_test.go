package pdf

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

type failWriteCloser struct {
	closed bool
}

func (f *failWriteCloser) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func (f *failWriteCloser) Close() error              { f.closed = true; return nil }

func TestAUD16FinishAndCloseClosesOnWriteError(t *testing.T) {
	fw := &failWriteCloser{}
	pw := NewPDFWriter(fw)
	if err := pw.FinishAndClose(); err == nil {
		t.Fatal("expected write error from FinishAndClose")
	}
	if !fw.closed {
		t.Fatal("FinishAndClose leaked writer handle on Finish error")
	}
}

func TestAUD16LoadImageFileClosesHandles(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))

	pngPath := filepath.Join(dir, "a.png")
	var pb bytes.Buffer
	_ = png.Encode(&pb, img)
	if err := os.WriteFile(pngPath, pb.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	jpgPath := filepath.Join(dir, "a.jpg")
	var jb bytes.Buffer
	_ = jpeg.Encode(&jb, img, nil)
	if err := os.WriteFile(jpgPath, jb.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	pw := NewPDFWriter(&out)
	pngImg, err := pw.LoadImageFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if pngImg.r != nil {
		t.Fatal("PNG file handle was not closed immediately after LoadImageFile")
	}
	jpgImg, err := pw.LoadImageFile(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !jpgImg.ownsReader || jpgImg.r == nil {
		t.Fatal("expected JPEG Imagefile to retain owned reader until finish")
	}
	if err := jpgImg.finish(); err != nil {
		t.Fatal(err)
	}
	if jpgImg.r != nil || jpgImg.ownsReader {
		t.Fatal("JPEG file handle was not closed in finish()")
	}
}
