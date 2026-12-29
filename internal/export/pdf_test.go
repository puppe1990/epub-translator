package export

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/puppe1990/epub-translator/internal/models"
)

func TestPDFChapterBody_usesTranslationWhenDone(t *testing.T) {
	body := PDFChapterBody(models.Chapter{
		Status:         "done",
		SourceText:     "<p>Hello source-xyz</p>",
		TranslatedText: "<p>Olá traduzido-abc</p>",
	})
	if body != "<p>Olá traduzido-abc</p>" {
		t.Errorf("body = %q", body)
	}
}

func TestPDFChapterBody_fallsBackToSource(t *testing.T) {
	pending := PDFChapterBody(models.Chapter{
		Status:     "pending",
		SourceText: "<p>Hello source-xyz</p>",
	})
	if pending != "<p>Hello source-xyz</p>" {
		t.Errorf("pending = %q", pending)
	}
	emptyDone := PDFChapterBody(models.Chapter{
		Status:         "done",
		SourceText:     "<p>Hello source-xyz</p>",
		TranslatedText: "   ",
	})
	if emptyDone != "<p>Hello source-xyz</p>" {
		t.Errorf("empty done = %q", emptyDone)
	}
}

func TestPDF_writesMagicTitleAndCover(t *testing.T) {
	book := models.Book{Title: "Livro Teste PDF", Author: "Autora", TargetLanguage: "pt-BR"}
	chapters := []models.Chapter{
		{Position: 1, Title: "Um", Status: "done", SourceText: "<p>Hello</p>", TranslatedText: "<p>Olá capítulo um com açaí.</p>"},
		{Position: 2, Title: "Dois", Status: "pending", SourceText: "<p>Still English.</p>"},
	}

	withoutCover, err := PDF(book, chapters, nil, "")
	if err != nil {
		t.Fatalf("PDF without cover: %v", err)
	}
	assertPDF(t, withoutCover, "Livro Teste PDF")

	withCover, err := PDF(book, chapters, onePixelPNG(t), "image/png")
	if err != nil {
		t.Fatalf("PDF with cover: %v", err)
	}
	assertPDF(t, withCover, "Livro Teste PDF")
	if !bytes.Contains(withCover, []byte("/XObject")) {
		t.Error("PDF com capa sem XObject de imagem")
	}
	if len(withCover) <= len(withoutCover) {
		t.Errorf("capa não aumentou o PDF: %d vs %d", len(withCover), len(withoutCover))
	}
}

func assertPDF(t *testing.T, raw []byte, title string) {
	t.Helper()
	if !bytes.HasPrefix(raw, []byte("%PDF")) {
		t.Fatalf("magic = %q", raw[:min(16, len(raw))])
	}
	if !bytes.Contains(raw, []byte(title)) && !bytes.Contains(raw, utf16BE(title)) {
		t.Errorf("metadado sem título %q", title)
	}
}

func utf16BE(s string) []byte {
	runes := []rune(s)
	out := make([]byte, 2+2*len(runes))
	out[0], out[1] = 0xFE, 0xFF
	for i, r := range runes {
		out[2+2*i] = byte(r >> 8)
		out[2+2*i+1] = byte(r)
	}
	return out
}

func onePixelPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPDF_emptyBookIsStillValid(t *testing.T) {
	raw, err := PDF(models.Book{Title: "Vazio"}, nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw[:4]), "%PDF") {
		t.Errorf("magic = %q", raw[:min(8, len(raw))])
	}
}
