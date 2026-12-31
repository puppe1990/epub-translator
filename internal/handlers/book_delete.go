package handlers

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/puppe1990/amarra-cais/pkg/cais/flash"
	"github.com/puppe1990/amarra-cais/pkg/cais/httpx"

	"github.com/puppe1990/epub-translator/internal/store"
)

func (h *BooksHandler) Delete(w http.ResponseWriter, r *http.Request, id int64) {
	book, err := h.store.FindBook(id)
	if errors.Is(err, store.ErrBookNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	if _, err := h.runner.Pause(id); err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	if err := h.store.DeleteBook(id); err != nil {
		if errors.Is(err, store.ErrBookNotFound) {
			http.NotFound(w, r)
			return
		}
		httpx.ServerError(w, err, h.cfg)
		return
	}
	removeStoredEPUB(h.booksDir, book.SourcePath)
	removeCustomCover(h.booksDir, id)
	flash.Set(w, "notice", "Tradução excluída.", h.cfg.CookieSecure())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func removeStoredEPUB(booksDir, sourcePath string) {
	path, ok := storedEPUBPath(booksDir, sourcePath)
	if !ok {
		return
	}
	_ = os.Remove(path)
}

func storedEPUBPath(booksDir, sourcePath string) (string, bool) {
	if booksDir == "" || sourcePath == "" {
		return "", false
	}
	cleanDir := filepath.Clean(booksDir)
	cleanPath := filepath.Clean(sourcePath)
	prefix := cleanDir + string(os.PathSeparator)
	if cleanPath == cleanDir || !strings.HasPrefix(cleanPath, prefix) {
		return "", false
	}
	return cleanPath, true
}
