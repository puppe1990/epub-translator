package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/puppe1990/amarra-cais/pkg/cais/httpx"
)

func parseTargetLanguage(requested string) (string, error) {
	trimmed := strings.TrimSpace(requested)
	if trimmed == "" {
		return "pt-BR", nil
	}
	for _, language := range targetLanguages {
		if strings.EqualFold(trimmed, language) {
			return language, nil
		}
	}
	return "", fmt.Errorf("idioma inválido: %s (use %s)", requested, strings.Join(targetLanguages, ", "))
}

func (h *APIHandler) Upload(w http.ResponseWriter, r *http.Request) {
	httpx.LimitBody(w, r, maxUpload+1<<20)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		httpx.CleanupMultipart(r)
		if httpx.BodyTooLarge(err) {
			writeAPIError(w, http.StatusRequestEntityTooLarge, "arquivo maior que 64 MB")
			return
		}
		writeAPIError(w, http.StatusUnprocessableEntity, "envio inválido: "+err.Error())
		return
	}
	defer httpx.CleanupMultipart(r)
	language, err := parseTargetLanguage(r.FormValue("target_language"))
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	file, header, err := r.FormFile("epub")
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, "anexe um arquivo .epub")
		return
	}
	defer func() { _ = file.Close() }()
	book, err := ingestEPUB(h.store, h.runner, h.booksDir, header.Filename, language, file, header.Size)
	if err != nil {
		var invalid *invalidUploadError
		if errors.As(err, &invalid) {
			writeAPIError(w, http.StatusUnprocessableEntity, invalid.Error())
			return
		}
		h.serverError(w, err)
		return
	}
	writeAPIData(w, http.StatusCreated, map[string]any{"book": apiBookFromModel(book)})
}
