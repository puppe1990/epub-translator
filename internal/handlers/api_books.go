package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/puppe1990/epub-translator/internal/store"
)

func (h *APIHandler) ListBooks(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && !slices.Contains(validBookStatuses, status) {
		writeAPIError(w, http.StatusUnprocessableEntity,
			fmt.Sprintf("status inválido: %s (use %s)", status, strings.Join(validBookStatuses, ", ")))
		return
	}
	books, err := h.store.ListBooks()
	if err != nil {
		h.serverError(w, err)
		return
	}
	output := make([]apiBook, 0, len(books))
	for _, book := range books {
		if status != "" && book.Status != status {
			continue
		}
		output = append(output, apiBookFromModel(book))
	}
	writeAPIData(w, http.StatusOK, map[string]any{"books": output})
}

func (h *APIHandler) ShowBook(w http.ResponseWriter, r *http.Request, id int64) {
	book, ok := h.findBookOrError(w, id)
	if !ok {
		return
	}
	chapters, err := h.store.ListChapters(id)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeAPIData(w, http.StatusOK, map[string]any{
		"book":     apiBookFromModel(book),
		"chapters": apiChaptersFromModels(chapters),
	})
}

func (h *APIHandler) Retry(w http.ResponseWriter, r *http.Request, id int64) {
	if _, ok := h.findBookOrError(w, id); !ok {
		return
	}
	started := h.runner.Start(id)
	writeAPIData(w, http.StatusOK, map[string]any{"book_id": id, "started": started})
}

func (h *APIHandler) Pause(w http.ResponseWriter, r *http.Request, id int64) {
	if _, ok := h.findBookOrError(w, id); !ok {
		return
	}
	stopped, err := h.runner.Pause(id)
	if err == nil && !stopped {
		err = h.store.PauseBook(id)
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	book, err := h.store.FindBook(id)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeAPIData(w, http.StatusOK, map[string]any{"book_id": id, "status": book.Status})
}

func (h *APIHandler) Delete(w http.ResponseWriter, r *http.Request, id int64) {
	book, ok := h.findBookOrError(w, id)
	if !ok {
		return
	}
	if _, err := h.runner.Pause(id); err != nil {
		h.serverError(w, err)
		return
	}
	if err := h.store.DeleteBook(id); err != nil {
		if errors.Is(err, store.ErrBookNotFound) {
			writeAPIError(w, http.StatusNotFound, fmt.Sprintf("livro %d não encontrado", id))
			return
		}
		h.serverError(w, err)
		return
	}
	removeStoredEPUB(h.booksDir, book.SourcePath)
	writeAPIData(w, http.StatusOK, map[string]any{"book_id": id, "deleted": true})
}

func (h *APIHandler) RetryChapter(w http.ResponseWriter, r *http.Request) {
	bookID, chapterID, ok := bookChapterIDs(r)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "livro ou capítulo inválido")
		return
	}
	chapter, err := h.store.FindChapter(chapterID)
	if err != nil || chapter.BookID != bookID {
		writeAPIError(w, http.StatusNotFound, fmt.Sprintf("capítulo %d não existe no livro %d", chapterID, bookID))
		return
	}
	if err := h.store.ResetChapter(chapterID); err != nil {
		h.serverError(w, err)
		return
	}
	h.runner.StartPreferred(bookID, chapterID)
	writeAPIData(w, http.StatusOK, map[string]any{
		"book_id":    bookID,
		"chapter_id": chapterID,
		"queued":     true,
	})
}
