package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/puppe1990/epub-translator/internal/models"
)

func TestRenderBookActions_includesEPUBAndPDFDownloads(t *testing.T) {
	html, err := RenderBookActions(models.Book{ID: 7, Status: "done"}, "csrf")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`href="/books/7/download"`,
		"Baixar EPUB",
		`href="/books/7/pdf"`,
		"Baixar PDF",
		"data-amarra-skip",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ações sem %q: %s", want, html)
		}
	}
}

func TestBooksShow_offersEPUBAndPDFDownloads(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, "")

	rr := httptest.NewRecorder()
	handler.Show(rr, httptest.NewRequest(http.MethodGet, "/books/1", nil), bookID)
	page := rr.Body.String()
	for _, want := range []string{
		"/books/1/download",
		"Baixar EPUB",
		"/books/1/pdf",
		"Baixar PDF",
		"data-amarra-skip",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("página sem %q", want)
		}
	}
}

func TestBooksPDF_servesTranslatedPDF(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	source := writeTestEPUB(t, t.TempDir())
	_, chapters := seedStoredBook(t, s, source)
	if err := s.SetChapterDone(chapters[0].ID, "<p>Olá um, traduzido.</p>"); err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	handler.PDF(rr, httptest.NewRequest(http.MethodGet, "/books/1/pdf", nil), 1)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q", ct)
	}
	if disp := rr.Header().Get("Content-Disposition"); !strings.Contains(disp, "livro-teste-pt-br.pdf") {
		t.Errorf("Content-Disposition = %q", disp)
	}
	if !bytes.HasPrefix(rr.Body.Bytes(), []byte("%PDF")) {
		t.Errorf("não é PDF: %q", rr.Body.Bytes()[:min(20, rr.Body.Len())])
	}
}

func TestBooksPDF_missingBookIsNotFound(t *testing.T) {
	handler, _, _, _ := newBooksHandler(t)
	rr := httptest.NewRecorder()
	handler.PDF(rr, httptest.NewRequest(http.MethodGet, "/books/99/pdf", nil), 99)
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d", rr.Code)
	}
}
