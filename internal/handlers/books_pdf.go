package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/puppe1990/amarra-cais/pkg/cais/httpx"

	"github.com/puppe1990/epub-translator/internal/epub"
	"github.com/puppe1990/epub-translator/internal/export"
	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/store"
)

// PDF monta um A4 com a capa do EPUB (quando houver) e o texto traduzido;
// capítulo ainda na fila sai no original, igual ao download do EPUB.
func (h *BooksHandler) PDF(w http.ResponseWriter, r *http.Request, id int64) {
	book, err := h.store.FindBook(id)
	if errors.Is(err, store.ErrBookNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	chapters, err := h.store.ListChapterBodies(id)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	cover, mime, err := epub.Cover(book.SourcePath)
	if err != nil {
		cover, mime = nil, ""
	}
	raw, err := export.PDF(book, chapters, cover, mime)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, pdfFilename(book)))
	_, _ = w.Write(raw)
}

func pdfFilename(book models.Book) string {
	return strings.TrimSuffix(downloadFilename(book), ".epub") + ".pdf"
}
