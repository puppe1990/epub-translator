package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/puppe1990/amarra-cais/pkg/cais"

	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/pipeline"
	"github.com/puppe1990/epub-translator/internal/store"
)

var validBookStatuses = []string{"pending", "translating", "paused", "done", "failed"}

// APIHandler expõe o estúdio em JSON para o CLI e o MCP. As rotas /api/v1
// ficam atrás de Bearer ADMIN_TOKEN (middleware.AdminAuth), fora da sessão.
type APIHandler struct {
	store    store.Store
	runner   *pipeline.Runner
	booksDir string
	cfg      cais.Config
}

func NewAPIHandler(s store.Store, runner *pipeline.Runner, booksDir string, cfg cais.Config) *APIHandler {
	return &APIHandler{store: s, runner: runner, booksDir: booksDir, cfg: cfg}
}

type apiErrorBody struct {
	Message string `json:"message"`
}

func writeAPIData(w http.ResponseWriter, status int, data any) {
	writeAPIJSON(w, status, map[string]any{"ok": true, "data": data})
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeAPIJSON(w, status, map[string]any{"ok": false, "error": apiErrorBody{Message: message}})
}

func writeAPIJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *APIHandler) serverError(w http.ResponseWriter, err error) {
	log.Printf("api epub-translator: %v", err)
	message := "erro interno"
	if !h.cfg.SanitizeErrors() {
		message = err.Error()
	}
	writeAPIError(w, http.StatusInternalServerError, message)
}

func (h *APIHandler) findBookOrError(w http.ResponseWriter, id int64) (models.Book, bool) {
	book, err := h.store.FindBook(id)
	if errors.Is(err, store.ErrBookNotFound) {
		writeAPIError(w, http.StatusNotFound, fmt.Sprintf("livro %d não encontrado", id))
		return models.Book{}, false
	}
	if err != nil {
		h.serverError(w, err)
		return models.Book{}, false
	}
	return book, true
}

func (h *APIHandler) Me(w http.ResponseWriter, r *http.Request) {
	writeAPIData(w, http.StatusOK, map[string]any{
		"app":              "epub-translator",
		"target_languages": targetLanguages,
	})
}

type apiBook struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	Author         string `json:"author"`
	SourceLanguage string `json:"source_language"`
	TargetLanguage string `json:"target_language"`
	Filename       string `json:"filename"`
	Status         string `json:"status"`
	TotalChapters  int    `json:"total_chapters"`
	DoneChapters   int    `json:"done_chapters"`
	FailedChapters int    `json:"failed_chapters"`
	CreatedAt      string `json:"created_at"`
}

type apiChapter struct {
	ID           int64  `json:"id"`
	BookID       int64  `json:"book_id"`
	Position     int    `json:"position"`
	DocPath      string `json:"doc_path"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Attempts     int    `json:"attempts"`
	Error        string `json:"error"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	SourceTokens int    `json:"source_tokens"`
	DurationMS   int64  `json:"duration_ms"`
	StartedAt    string `json:"started_at"`
	FinishedAt   string `json:"finished_at"`
}

func apiBookFromModel(book models.Book) apiBook {
	return apiBook{
		ID:             book.ID,
		Title:          book.Title,
		Author:         book.Author,
		SourceLanguage: book.SourceLanguage,
		TargetLanguage: book.TargetLanguage,
		Filename:       book.Filename,
		Status:         book.Status,
		TotalChapters:  book.TotalChapters,
		DoneChapters:   book.DoneChapters,
		FailedChapters: book.FailedChapters,
		CreatedAt:      book.CreatedAt,
	}
}

// apiChapterFromModel nunca inclui source_text/translated_text: o CLI e o MCP
// trabalham com progresso e metadados, não com o corpo dos capítulos.
func apiChapterFromModel(chapter models.Chapter) apiChapter {
	return apiChapter{
		ID:           chapter.ID,
		BookID:       chapter.BookID,
		Position:     chapter.Position,
		DocPath:      chapter.DocPath,
		Title:        chapter.Title,
		Status:       chapter.Status,
		Attempts:     chapter.Attempts,
		Error:        chapter.Error,
		Provider:     chapter.Provider,
		Model:        chapter.Model,
		SourceTokens: chapter.SourceTokens,
		DurationMS:   chapter.DurationMS,
		StartedAt:    chapter.StartedAt,
		FinishedAt:   chapter.FinishedAt,
	}
}

func apiChaptersFromModels(chapters []models.Chapter) []apiChapter {
	out := make([]apiChapter, 0, len(chapters))
	for _, chapter := range chapters {
		out = append(out, apiChapterFromModel(chapter))
	}
	return out
}
