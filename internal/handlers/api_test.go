package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/puppe1990/amarra-cais/pkg/cais"

	"github.com/puppe1990/epub-translator/internal/pipeline"
	"github.com/puppe1990/epub-translator/internal/store"
)

type apiTestEnvelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func decodeAPIEnvelope(t *testing.T, rr *httptest.ResponseRecorder) apiTestEnvelope {
	t.Helper()
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, body = %s", ct, rr.Body.String())
	}
	var envelope apiTestEnvelope
	if err := json.Unmarshal(rr.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("envelope JSON inválido: %v (%s)", err, rr.Body.String())
	}
	return envelope
}

func newAPIHandler(t *testing.T) (*APIHandler, store.Store, *pipeline.Runner, string) {
	t.Helper()
	s := setupTestStore(t)
	runner := pipeline.NewRunner(s, fakeTranslator{})
	booksDir := t.TempDir()
	handler := NewAPIHandler(s, runner, booksDir, cais.Config{Env: "test"})
	return handler, s, runner, booksDir
}

func TestAPIListBooks_returnsSummaryAndFiltersByStatus(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	firstID, _ := seedStoredBook(t, s, "")
	if err := s.SetBookStatus(firstID, "done"); err != nil {
		t.Fatal(err)
	}
	secondID, _ := seedStoredBook(t, s, "")

	rr := httptest.NewRecorder()
	api.ListBooks(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	if !envelope.OK {
		t.Fatalf("ok = false: %s", rr.Body.String())
	}
	var payload struct {
		Books []struct {
			ID             int64  `json:"id"`
			Title          string `json:"title"`
			Status         string `json:"status"`
			TargetLanguage string `json:"target_language"`
			TotalChapters  int    `json:"total_chapters"`
			DoneChapters   int    `json:"done_chapters"`
			FailedChapters int    `json:"failed_chapters"`
			CreatedAt      string `json:"created_at"`
		} `json:"books"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Books) != 2 {
		t.Fatalf("books = %d, esperado 2", len(payload.Books))
	}
	if payload.Books[0].ID != secondID || payload.Books[1].ID != firstID {
		t.Errorf("ordem = %d, %d (esperado %d, %d)", payload.Books[0].ID, payload.Books[1].ID, secondID, firstID)
	}
	if payload.Books[1].Title != "Livro Teste" || payload.Books[1].Status != "done" ||
		payload.Books[1].TotalChapters != 2 || payload.Books[1].TargetLanguage != "pt-BR" {
		t.Errorf("livro resumido = %+v", payload.Books[1])
	}

	rr = httptest.NewRecorder()
	api.ListBooks(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books?status=done", nil))
	envelope = decodeAPIEnvelope(t, rr)
	payload.Books = nil
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Books) != 1 || payload.Books[0].ID != firstID {
		t.Errorf("filtro status=done = %+v", payload.Books)
	}

	rr = httptest.NewRecorder()
	api.ListBooks(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books?status=xyz", nil))
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status inválido: code = %d", rr.Code)
	}
	envelope = decodeAPIEnvelope(t, rr)
	if envelope.OK || envelope.Error == nil || !strings.Contains(envelope.Error.Message, "status inválido: xyz") {
		t.Errorf("erro = %+v", envelope.Error)
	}
}

func TestAPIShowBook_returnsBookAndChaptersWithoutBodies(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	bookID, chapters := seedStoredBook(t, s, "")
	if err := s.SetChapterDone(chapters[0].ID, "<p>Olá um.</p>"); err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	api.ShowBook(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books/1", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	var payload struct {
		Book struct {
			ID            int64  `json:"id"`
			Title         string `json:"title"`
			Status        string `json:"status"`
			TotalChapters int    `json:"total_chapters"`
			DoneChapters  int    `json:"done_chapters"`
		} `json:"book"`
		Chapters []struct {
			ID           int64  `json:"id"`
			BookID       int64  `json:"book_id"`
			Position     int    `json:"position"`
			Title        string `json:"title"`
			Status       string `json:"status"`
			SourceTokens int    `json:"source_tokens"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Book.ID != bookID || payload.Book.TotalChapters != 2 || payload.Book.DoneChapters != 1 {
		t.Errorf("book = %+v", payload.Book)
	}
	if len(payload.Chapters) != 2 || payload.Chapters[0].Status != "done" || payload.Chapters[0].Position != 1 {
		t.Errorf("chapters = %+v", payload.Chapters)
	}
	raw := rr.Body.String()
	for _, forbidden := range []string{"Olá um", "source_text", "translated_text", "source_path"} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("API vazou %q: %s", forbidden, raw)
		}
	}
}

func TestAPIShowBook_unknownReturnsJSONNotFound(t *testing.T) {
	api, _, _, _ := newAPIHandler(t)
	rr := httptest.NewRecorder()
	api.ShowBook(rr, httptest.NewRequest(http.MethodGet, "/api/v1/books/99", nil), 99)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rr.Code)
	}
	envelope := decodeAPIEnvelope(t, rr)
	if envelope.OK || envelope.Error == nil || !strings.Contains(envelope.Error.Message, "livro 99 não encontrado") {
		t.Errorf("erro = %+v", envelope.Error)
	}
}

func TestAPIMe_returnsAppAndTargetLanguages(t *testing.T) {
	api, _, _, _ := newAPIHandler(t)
	rr := httptest.NewRecorder()
	api.Me(rr, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	envelope := decodeAPIEnvelope(t, rr)
	if !envelope.OK {
		t.Fatal("ok = false")
	}
	var payload struct {
		App             string   `json:"app"`
		TargetLanguages []string `json:"target_languages"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.App != "epub-translator" || len(payload.TargetLanguages) == 0 {
		t.Errorf("me = %+v", payload)
	}
}

func TestAPIRetry_startsQueueAndTranslatesBook(t *testing.T) {
	api, s, runner, _ := newAPIHandler(t)
	bookID, _ := seedStoredBook(t, s, "")

	rr := httptest.NewRecorder()
	api.Retry(rr, httptest.NewRequest(http.MethodPost, "/api/v1/books/1/retry", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	var payload struct {
		BookID  int64 `json:"book_id"`
		Started bool  `json:"started"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BookID != bookID || !payload.Started {
		t.Errorf("retry = %+v", payload)
	}
	runner.Wait(bookID)
	book, err := s.FindBook(bookID)
	if err != nil {
		t.Fatal(err)
	}
	if book.Status != "done" || book.DoneChapters != 2 {
		t.Errorf("livro após retry = %+v", book)
	}

	rr = httptest.NewRecorder()
	api.Retry(rr, httptest.NewRequest(http.MethodPost, "/api/v1/books/99/retry", nil), 99)
	if rr.Code != http.StatusNotFound {
		t.Errorf("retry inexistente: status = %d", rr.Code)
	}
}

func TestAPIPause_marksBookPausedAndReturnsStatus(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	bookID, _ := seedStoredBook(t, s, "")

	rr := httptest.NewRecorder()
	api.Pause(rr, httptest.NewRequest(http.MethodPost, "/api/v1/books/1/pause", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	var payload struct {
		BookID int64  `json:"book_id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BookID != bookID || payload.Status != "paused" {
		t.Errorf("pause = %+v", payload)
	}
	book, _ := s.FindBook(bookID)
	if book.Status != "paused" {
		t.Errorf("status no banco = %q", book.Status)
	}

	rr = httptest.NewRecorder()
	api.Pause(rr, httptest.NewRequest(http.MethodPost, "/api/v1/books/99/pause", nil), 99)
	if rr.Code != http.StatusNotFound {
		t.Errorf("pause inexistente: status = %d", rr.Code)
	}
}

func TestAPIDelete_removesBookAndStoredEPUB(t *testing.T) {
	api, s, _, booksDir := newAPIHandler(t)
	source := writeTestEPUB(t, booksDir)
	bookID, _ := seedStoredBook(t, s, source)

	rr := httptest.NewRecorder()
	api.Delete(rr, httptest.NewRequest(http.MethodPost, "/api/v1/books/1/delete", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	var payload struct {
		BookID  int64 `json:"book_id"`
		Deleted bool  `json:"deleted"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BookID != bookID || !payload.Deleted {
		t.Errorf("delete = %+v", payload)
	}
	if _, err := s.FindBook(bookID); err == nil {
		t.Error("livro continua no banco")
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Errorf("EPUB armazenado não foi removido: err = %v", err)
	}

	rr = httptest.NewRecorder()
	api.Delete(rr, httptest.NewRequest(http.MethodPost, "/api/v1/books/99/delete", nil), 99)
	if rr.Code != http.StatusNotFound {
		t.Errorf("delete inexistente: status = %d", rr.Code)
	}
}

func TestAPIRetryChapter_resetsAndQueuesChapter(t *testing.T) {
	api, s, runner, _ := newAPIHandler(t)
	bookID, chapters := seedStoredBook(t, s, "")
	if err := s.SetChapterFailed(chapters[1].ID, "boom"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBookStatus(bookID, "failed"); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/books/1/chapters/2/retry", nil)
	req.SetPathValue("id", strconv.FormatInt(bookID, 10))
	req.SetPathValue("chapterID", strconv.FormatInt(chapters[1].ID, 10))
	rr := httptest.NewRecorder()
	api.RetryChapter(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	var payload struct {
		BookID    int64 `json:"book_id"`
		ChapterID int64 `json:"chapter_id"`
		Queued    bool  `json:"queued"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BookID != bookID || payload.ChapterID != chapters[1].ID || !payload.Queued {
		t.Errorf("retry chapter = %+v", payload)
	}
	runner.Wait(bookID)
	chapter, err := s.FindChapter(chapters[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if chapter.Status != "done" {
		t.Errorf("capítulo após retry = %+v", chapter)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/books/1/chapters/999/retry", nil)
	req.SetPathValue("id", strconv.FormatInt(bookID, 10))
	req.SetPathValue("chapterID", "999")
	rr = httptest.NewRecorder()
	api.RetryChapter(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Errorf("capítulo inexistente: status = %d", rr.Code)
	}
	envelope = decodeAPIEnvelope(t, rr)
	if envelope.OK || envelope.Error == nil {
		t.Errorf("erro esperado para capítulo inexistente: %s", rr.Body.String())
	}
}
