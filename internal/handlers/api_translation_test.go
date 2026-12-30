package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func apiTranslationRequest(t *testing.T, bookID, chapterID int64, body string) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/books/1/chapters/2/translation", bytes.NewBufferString(body))
	req.SetPathValue("id", strconv.FormatInt(bookID, 10))
	req.SetPathValue("chapterID", strconv.FormatInt(chapterID, 10))
	req.Header.Set("Content-Type", "application/json")
	return httptest.NewRecorder(), req
}

func TestAPISaveChapterTranslation_persistsAndMarksBookDone(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	bookID, chapters := seedStoredBook(t, s, "")
	if err := s.SetBookStatus(bookID, "paused"); err != nil {
		t.Fatal(err)
	}

	rr, req := apiTranslationRequest(t, bookID, chapters[0].ID, `{"translated_text":"<p>Olá um.</p>","provider":"gemini-web","model":"gemini-auto"}`)
	api.SaveChapterTranslation(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope := decodeAPIEnvelope(t, rr)
	var payload struct {
		BookID     int64  `json:"book_id"`
		ChapterID  int64  `json:"chapter_id"`
		Status     string `json:"status"`
		BookStatus string `json:"book_status"`
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BookID != bookID || payload.ChapterID != chapters[0].ID || payload.Status != "done" || payload.BookStatus != "paused" {
		t.Errorf("payload = %+v", payload)
	}
	chapter, err := s.FindChapter(chapters[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if chapter.Status != "done" || chapter.TranslatedText != "<p>Olá um.</p>" || chapter.Provider != "gemini-web" || chapter.Model != "gemini-auto" {
		t.Errorf("capítulo = %+v", chapter)
	}

	rr, req = apiTranslationRequest(t, bookID, chapters[1].ID, `{"translated_text":"<p>Olá dois.</p>","provider":"gemini-web","model":"gemini-auto"}`)
	api.SaveChapterTranslation(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}
	envelope = decodeAPIEnvelope(t, rr)
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BookStatus != "done" {
		t.Errorf("book_status = %q, esperado done", payload.BookStatus)
	}
	book, _ := s.FindBook(bookID)
	if book.Status != "done" || book.DoneChapters != 2 {
		t.Errorf("livro = %+v", book)
	}
}

func TestAPISaveChapterTranslation_rejectsInvalidRequests(t *testing.T) {
	api, s, _, _ := newAPIHandler(t)
	bookID, chapters := seedStoredBook(t, s, "")

	rr, req := apiTranslationRequest(t, bookID, chapters[0].ID, `{"translated_text":"   "}`)
	api.SaveChapterTranslation(rr, req)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("texto vazio: status = %d", rr.Code)
	}
	envelope := decodeAPIEnvelope(t, rr)
	if envelope.OK || envelope.Error == nil || !strings.Contains(envelope.Error.Message, "translated_text") {
		t.Errorf("erro texto vazio = %+v", envelope.Error)
	}

	rr, req = apiTranslationRequest(t, bookID, chapters[0].ID, `{`)
	api.SaveChapterTranslation(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("json inválido: status = %d", rr.Code)
	}
	if envelope = decodeAPIEnvelope(t, rr); envelope.OK {
		t.Error("json inválido não pode retornar ok")
	}

	rr, req = apiTranslationRequest(t, bookID, 999, `{"translated_text":"<p>x</p>"}`)
	api.SaveChapterTranslation(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Errorf("capítulo inexistente: status = %d", rr.Code)
	}
	if envelope = decodeAPIEnvelope(t, rr); envelope.OK || envelope.Error == nil {
		t.Errorf("erro capítulo inexistente = %+v", envelope.Error)
	}
}
