package handlers

import (
	"bytes"
	"fmt"
	"net/http"

	"github.com/puppe1990/epub-translator/internal/epub"
	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/store"
)

func rebuildTranslatedEPUB(s store.Store, book models.Book, booksDir string) ([]byte, error) {
	translations, err := s.ChapterTranslations(book.ID)
	if err != nil {
		return nil, err
	}
	cover, mime, custom := loadCustomCover(booksDir, book.ID)
	var buffer bytes.Buffer
	if custom {
		if err := epub.RebuildWithCover(book.SourcePath, translations, book.TargetLanguage, cover, mime, &buffer); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	}
	if err := epub.Rebuild(book.SourcePath, translations, book.TargetLanguage, &buffer); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func writeAttachment(w http.ResponseWriter, contentType, filename string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write(body)
}
