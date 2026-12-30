package handlers

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIDownload_servesRebuiltEPUBWithTranslatedChapters(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	source := writeTestEPUB(t, t.TempDir())
	bookID, chapters := seedStoredBook(t, s, source)
	if err := s.SetChapterDone(chapters[0].ID, "<p>Olá um.</p>"); err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	api.Download(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books/1/download", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/epub+zip" {
		t.Errorf("Content-Type = %q", ct)
	}
	if disp := rr.Header().Get("Content-Disposition"); !strings.Contains(disp, `filename="livro-teste-pt-br.epub"`) {
		t.Errorf("Content-Disposition = %q", disp)
	}
	reader, err := zip.NewReader(bytes.NewReader(rr.Body.Bytes()), int64(rr.Body.Len()))
	if err != nil {
		t.Fatalf("resposta não é zip: %v", err)
	}
	contents := map[string]string{}
	for _, file := range reader.File {
		if file.Name != "OEBPS/ch01.xhtml" && file.Name != "OEBPS/ch02.xhtml" {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(opened)
		_ = opened.Close()
		contents[file.Name] = string(raw)
	}
	if !strings.Contains(contents["OEBPS/ch01.xhtml"], "Olá um.") {
		t.Errorf("capítulo traduzido ausente: %s", contents["OEBPS/ch01.xhtml"])
	}
	if !strings.Contains(contents["OEBPS/ch02.xhtml"], "Hello two.") {
		t.Errorf("capítulo não traduzido deveria sair no original: %s", contents["OEBPS/ch02.xhtml"])
	}
}

func TestAPIDownloadPDF_servesPDFAndUnknownBookIsJSON404(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	source := writeTestEPUB(t, t.TempDir())
	bookID, chapters := seedStoredBook(t, s, source)
	if err := s.SetChapterDone(chapters[0].ID, "<p>Olá um, traduzido.</p>"); err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	api.PDF(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books/1/pdf", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q", ct)
	}
	if disp := rr.Header().Get("Content-Disposition"); !strings.Contains(disp, `filename="livro-teste-pt-br.pdf"`) {
		t.Errorf("Content-Disposition = %q", disp)
	}
	if !bytes.HasPrefix(rr.Body.Bytes(), []byte("%PDF")) {
		t.Errorf("não é PDF: %q", rr.Body.Bytes()[:min(20, rr.Body.Len())])
	}

	rr = httptest.NewRecorder()
	api.Download(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books/99/download", nil), 99)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("download inexistente: status = %d", rr.Code)
	}
	envelope := decodeAPIEnvelope(t, rr)
	if envelope.OK || envelope.Error == nil || !strings.Contains(envelope.Error.Message, "livro 99 não encontrado") {
		t.Errorf("erro = %+v", envelope.Error)
	}
}
