package handlers

import (
	"errors"
	"net/http"

	"github.com/puppe1990/amarra-cais/pkg/cais/httpx"

	"github.com/puppe1990/epub-translator/internal/epub"
	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/store"
)

// Cover serve a imagem de capa: a nova capa enviada pelo usuário tem
// precedência sobre a imagem extraída do EPUB original (data/books). Sem
// capa — ou com o arquivo sumido — a página cai no placeholder verde.
func (h *BooksHandler) Cover(w http.ResponseWriter, r *http.Request, id int64) {
	book, err := h.store.FindBook(id)
	if errors.Is(err, store.ErrBookNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	data, mime, ok := loadCustomCover(h.booksDir, id)
	if !ok {
		data, mime, err = epub.Cover(book.SourcePath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func bookCoverForExport(booksDir string, book models.Book) ([]byte, string, error) {
	if data, mime, ok := loadCustomCover(booksDir, book.ID); ok {
		return data, mime, nil
	}
	return epub.Cover(book.SourcePath)
}

func (h *BooksHandler) withCoverInfo(view bookView) bookView {
	view.CoverVersion = "pt"
	if version, ok := statCustomCover(h.booksDir, view.ID); ok {
		view.HasCover = true
		view.CoverVersion = version
		return view
	}
	view.HasCover = epub.HasCover(view.SourcePath)
	return view
}

func (h *BooksHandler) bookViewsWithCovers(books []models.Book) []bookView {
	views := bookViews(books)
	for index := range views {
		views[index] = h.withCoverInfo(views[index])
	}
	return views
}
