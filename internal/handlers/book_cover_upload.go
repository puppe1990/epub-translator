package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/puppe1990/amarra-cais/pkg/cais/flash"
	"github.com/puppe1990/amarra-cais/pkg/cais/httpx"

	"github.com/puppe1990/epub-translator/internal/store"
)

const (
	maxCoverUpload = 8 << 20
	maxCoverSide   = 12000
	maxCoverPixels = 20_000_000
)

type invalidCoverError struct{ message string }

func (e *invalidCoverError) Error() string { return e.message }

// customCoverPath fica ao lado dos EPUBs enviados, com nome derivado do id do
// livro — o delete do livro remove o arquivo junto com o EPUB original.
func customCoverPath(booksDir string, bookID int64) string {
	return filepath.Join(booksDir, fmt.Sprintf("book-%d-cover", bookID))
}

func statCustomCover(booksDir string, bookID int64) (string, bool) {
	info, err := os.Stat(customCoverPath(booksDir, bookID))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", false
	}
	return strconv.FormatInt(info.ModTime().UnixNano(), 10), true
}

func loadCustomCover(booksDir string, bookID int64) ([]byte, string, bool) {
	data, err := os.ReadFile(customCoverPath(booksDir, bookID))
	if err != nil || len(data) == 0 {
		return nil, "", false
	}
	mime := http.DetectContentType(data)
	if mime != "image/jpeg" && mime != "image/png" {
		return nil, "", false
	}
	return data, mime, true
}

func saveCustomCover(booksDir string, bookID int64, data []byte) error {
	if err := os.MkdirAll(booksDir, 0o755); err != nil {
		return fmt.Errorf("criar diretório de capas: %w", err)
	}
	temp, err := os.CreateTemp(booksDir, "cover-*.tmp")
	if err != nil {
		return fmt.Errorf("criar capa temporária: %w", err)
	}
	tempPath := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return fmt.Errorf("salvar capa: %w", err)
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return fmt.Errorf("ajustar permissões da capa: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("fechar capa: %w", err)
	}
	if err := os.Rename(tempPath, customCoverPath(booksDir, bookID)); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("guardar capa: %w", err)
	}
	return nil
}

func removeCustomCover(booksDir string, bookID int64) {
	if booksDir == "" || bookID <= 0 {
		return
	}
	_ = os.Remove(customCoverPath(booksDir, bookID))
}

func validateCoverImage(data []byte) error {
	if len(data) == 0 {
		return &invalidCoverError{message: "envie uma imagem JPG ou PNG"}
	}
	mime := http.DetectContentType(data)
	if mime != "image/jpeg" && mime != "image/png" {
		return &invalidCoverError{message: "formato inválido: envie uma imagem JPG ou PNG"}
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return &invalidCoverError{message: "não consegui ler a imagem — verifique se o arquivo é um JPG ou PNG válido"}
	}
	if config.Width > maxCoverSide || config.Height > maxCoverSide || config.Width*config.Height > maxCoverPixels {
		return &invalidCoverError{message: fmt.Sprintf("imagem muito grande (%dx%d): use até %d megapixels", config.Width, config.Height, maxCoverPixels/1_000_000)}
	}
	return nil
}

// UploadCover recebe a nova capa (multipart, campo "cover") e redireciona de
// volta para o livro; erros de entrada viram flash para não perder a página.
func (h *BooksHandler) UploadCover(w http.ResponseWriter, r *http.Request, id int64) {
	if _, err := h.store.FindBook(id); err != nil {
		if errors.Is(err, store.ErrBookNotFound) {
			http.NotFound(w, r)
			return
		}
		httpx.ServerError(w, err, h.cfg)
		return
	}
	data, err := readCoverUpload(w, r)
	if err != nil {
		var invalid *invalidCoverError
		if errors.As(err, &invalid) {
			flash.Set(w, "error", invalid.Error(), h.cfg.CookieSecure())
			http.Redirect(w, r, fmt.Sprintf("/books/%d", id), http.StatusSeeOther)
			return
		}
		httpx.ServerError(w, err, h.cfg)
		return
	}
	if err := saveCustomCover(h.booksDir, id, data); err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	flash.Set(w, "notice", "Capa atualizada.", h.cfg.CookieSecure())
	http.Redirect(w, r, fmt.Sprintf("/books/%d", id), http.StatusSeeOther)
}

func readCoverUpload(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCoverUpload+1<<20)
	defer httpx.CleanupMultipart(r)
	if err := r.ParseMultipartForm(maxCoverUpload); err != nil {
		if httpx.BodyTooLarge(err) {
			return nil, &invalidCoverError{message: "imagem maior que 8 MB"}
		}
		return nil, &invalidCoverError{message: "envio inválido: " + err.Error()}
	}
	file, header, err := r.FormFile("cover")
	if err != nil {
		return nil, &invalidCoverError{message: "anexe uma imagem JPG ou PNG"}
	}
	defer func() { _ = file.Close() }()
	if header.Size > maxCoverUpload {
		return nil, &invalidCoverError{message: "imagem maior que 8 MB"}
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCoverUpload+1))
	if err != nil {
		return nil, fmt.Errorf("ler imagem: %w", err)
	}
	if len(data) > maxCoverUpload {
		return nil, &invalidCoverError{message: "imagem maior que 8 MB"}
	}
	if err := validateCoverImage(data); err != nil {
		return nil, err
	}
	return data, nil
}
