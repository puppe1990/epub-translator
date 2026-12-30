package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/puppe1990/epub-translator/internal/pipeline"
)

func apiMultipartBody(t *testing.T, fileName string, content []byte, language string) (io.Reader, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if fileName != "" {
		part, err := writer.CreateFormFile("epub", fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if language != "" {
		if err := writer.WriteField("target_language", language); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func TestAPIUpload_createsBookAndStartsTranslation(t *testing.T) {
	api, s, runner, booksDir := newAPIHandler(t)
	source, err := os.ReadFile(writeTestEPUB(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	body, contentType := apiMultipartBody(t, "livro.epub", source, "pt-BR")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/books", body)
	req.Header.Set("Content-Type", contentType)
	rr := httptest.NewRecorder()
	api.Upload(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	if !envelope.OK {
		t.Fatal("ok = false")
	}
	var payload struct {
		Book struct {
			ID             int64  `json:"id"`
			Title          string `json:"title"`
			Author         string `json:"author"`
			TargetLanguage string `json:"target_language"`
			TotalChapters  int    `json:"total_chapters"`
		} `json:"book"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	book := payload.Book
	if book.ID == 0 || book.Title != "Livro Teste" || book.TargetLanguage != "pt-BR" || book.TotalChapters != 2 {
		t.Errorf("book = %+v", book)
	}
	stored, err := s.FindBook(book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.SourcePath, booksDir) {
		t.Errorf("source guardado fora de %s: %q", booksDir, stored.SourcePath)
	}
	runner.Wait(book.ID)
	stored, _ = s.FindBook(book.ID)
	if stored.Status != "done" || stored.DoneChapters != 2 {
		t.Errorf("livro após pipeline = %+v", stored)
	}
}

func TestAPIUpload_rejectsInvalidEPUBAndUnknownLanguage(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	source, err := os.ReadFile(writeTestEPUB(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		fileName   string
		content    []byte
		language   string
		wantStatus int
		wantError  string
	}{
		{"não-epub", "nao-epub.epub", []byte("isto não é um epub"), "pt-BR", http.StatusUnprocessableEntity, "não consegui ler o EPUB"},
		{"idioma desconhecido", "livro.epub", source, "xx", http.StatusUnprocessableEntity, "idioma inválido: xx"},
		{"sem arquivo", "", nil, "pt-BR", http.StatusUnprocessableEntity, "anexe um arquivo .epub"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, contentType := apiMultipartBody(t, tc.fileName, tc.content, tc.language)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/books", body)
			req.Header.Set("Content-Type", contentType)
			rr := httptest.NewRecorder()
			api.Upload(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
			}
			envelope := decodeAPIEnvelope(t, rr)
			if envelope.OK || envelope.Error == nil || !strings.Contains(envelope.Error.Message, tc.wantError) {
				t.Errorf("erro = %+v", envelope.Error)
			}
		})
	}
	books, err := s.ListBooks()
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 0 {
		t.Errorf("livros criados em uploads inválidos: %+v", books)
	}
}

func TestIngestEPUB_rejectsOversizedFile(t *testing.T) {
	s := setupTestStore(t)
	runner := pipeline.NewRunner(s, fakeTranslator{})
	_, err := ingestEPUB(s, runner, t.TempDir(), "grande.epub", "pt-BR", strings.NewReader(""), maxUpload+1)
	if err == nil {
		t.Fatal("esperado erro de tamanho")
	}
	var invalid *invalidUploadError
	if !errors.As(err, &invalid) || !strings.Contains(invalid.Error(), "arquivo maior que 64 MB") {
		t.Errorf("erro = %v", err)
	}
}
