package handlers

import (
	"fmt"
	"io"
	"os"

	"github.com/puppe1990/epub-translator/internal/epub"
	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/pipeline"
	"github.com/puppe1990/epub-translator/internal/store"
)

const maxUpload = 64 << 20

// invalidUploadError separa erro de entrada (422) de falha interna (500) nos
// handlers HTML e JSON do upload.
type invalidUploadError struct{ message string }

func (e *invalidUploadError) Error() string { return e.message }

func ingestEPUB(s store.Store, runner *pipeline.Runner, booksDir, filename, targetLanguage string, source io.Reader, size int64) (models.Book, error) {
	if size > maxUpload {
		return models.Book{}, &invalidUploadError{message: "arquivo maior que 64 MB"}
	}
	if err := os.MkdirAll(booksDir, 0o755); err != nil {
		return models.Book{}, fmt.Errorf("criar diretório de livros: %w", err)
	}
	path, err := writeUploadTemp(booksDir, source)
	if err != nil {
		return models.Book{}, err
	}
	parsed, err := epub.Parse(path)
	if err != nil {
		_ = os.Remove(path)
		return models.Book{}, &invalidUploadError{message: "não consegui ler o EPUB: " + err.Error()}
	}
	bookID, err := createBookFromEPUB(s, parsed, filename, targetLanguage, path)
	if err != nil {
		_ = os.Remove(path)
		return models.Book{}, err
	}
	if runner != nil {
		runner.Start(bookID)
	}
	book, err := s.FindBook(bookID)
	if err != nil {
		return models.Book{}, fmt.Errorf("buscar livro criado: %w", err)
	}
	return book, nil
}

func writeUploadTemp(booksDir string, source io.Reader) (string, error) {
	temp, err := os.CreateTemp(booksDir, "book-*.epub")
	if err != nil {
		return "", fmt.Errorf("criar arquivo temporário: %w", err)
	}
	path := temp.Name()
	if _, err := io.Copy(temp, source); err != nil {
		_ = temp.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("salvar EPUB: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("fechar EPUB: %w", err)
	}
	return path, nil
}

func createBookFromEPUB(s store.Store, parsed epub.Book, filename, targetLanguage, path string) (int64, error) {
	title := parsed.Title
	if title == "" {
		title = filename
	}
	bookID, err := s.CreateBook(models.Book{
		Title:          title,
		Author:         parsed.Author,
		SourceLanguage: parsed.Language,
		TargetLanguage: targetLanguage,
		Filename:       filename,
		SourcePath:     path,
	})
	if err != nil {
		return 0, fmt.Errorf("criar livro: %w", err)
	}
	chapters := make([]models.Chapter, 0, len(parsed.Documents))
	for index, doc := range parsed.Documents {
		chapters = append(chapters, models.Chapter{
			Position:   index + 1,
			DocPath:    doc.Path,
			Title:      doc.Title,
			SourceText: doc.Body,
		})
	}
	if err := s.CreateChapters(bookID, chapters); err != nil {
		return 0, fmt.Errorf("criar capítulos: %w", err)
	}
	return bookID, nil
}
