package handlers

import (
	"net/http"
)

func (h *APIHandler) Download(w http.ResponseWriter, r *http.Request, id int64) {
	book, ok := h.findBookOrError(w, id)
	if !ok {
		return
	}
	raw, err := rebuildTranslatedEPUB(h.store, book, h.booksDir)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeAttachment(w, "application/epub+zip", downloadFilename(book), raw)
}

func (h *APIHandler) PDF(w http.ResponseWriter, r *http.Request, id int64) {
	book, ok := h.findBookOrError(w, id)
	if !ok {
		return
	}
	raw, err := buildTranslatedPDF(h.store, book, h.booksDir)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeAttachment(w, "application/pdf", pdfFilename(book), raw)
}
