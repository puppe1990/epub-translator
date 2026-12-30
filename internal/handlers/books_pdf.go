package handlers

import (
	"errors"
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
	raw, err := buildTranslatedPDF(h.store, book)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	writeAttachment(w, "application/pdf", pdfFilename(book), raw)
}

func buildTranslatedPDF(s store.Store, book models.Book) ([]byte, error) {
	chapters, err := s.ListChapterBodies(book.ID)
	if err != nil {
		return nil, err
	}
	cover, mime, err := epub.Cover(book.SourcePath)
	if err != nil {
		cover, mime = nil, ""
	}
	return export.PDF(book, chapters, cover, mime)
}

func pdfFilename(book models.Book) string {
	return strings.TrimSuffix(downloadFilename(book), ".epub") + ".pdf"
}
