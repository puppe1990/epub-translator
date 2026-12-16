package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppe1990/amarra-cais/pkg/cais"

	"github.com/puppe1990/epub-translator/internal/pipeline"
	"github.com/puppe1990/epub-translator/internal/store"
)

func TestBooksShow_rendersDeleteConfirmDialogOutsideActions(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, "")
	rr := httptest.NewRecorder()
	handler.Show(rr, httptest.NewRequest(http.MethodGet, "/books/1", nil), bookID)
	page := rr.Body.String()
	for _, want := range []string{
		`id="book-delete"`,
		`amarra-hook="dialog"`,
		`data-amarra-dialog-open`,
		"Tem certeza?",
		`action="/books/1/delete"`,
		"Excluir tradução",
		"Cancelar",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("página do livro sem %q", want)
		}
	}

	book, err := s.FindBook(bookID)
	if err != nil {
		t.Fatal(err)
	}
	actions, err := RenderBookActions(book, "csrf")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(actions, `id="book-delete"`) || strings.Contains(actions, "Tem certeza?") {
		t.Error("a modal de exclusão não pode ficar em #book-actions — o SSE apagaria ela")
	}
}

func TestBooksIndex_rendersDeleteConfirmOnLibraryRow(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	seedStoredBook(t, s, "")
	rr := httptest.NewRecorder()
	handler.Index(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	page := rr.Body.String()
	for _, want := range []string{
		`action="/books/1/delete"`,
		"Tem certeza?",
		`data-amarra-dialog-open`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("estante sem %q", want)
		}
	}
}

func TestBooksDelete_removesBookChaptersAndSourceFile(t *testing.T) {
	handler, s, _, booksDir := newBooksHandler(t)
	source := filepath.Join(booksDir, "book-test.epub")
	if err := os.WriteFile(source, []byte("epub"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "keep.epub")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	bookID, _ := seedStoredBook(t, s, source)

	rr := httptest.NewRecorder()
	handler.Delete(rr, httptest.NewRequest(http.MethodPost, "/books/1/delete", nil), bookID)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/" {
		t.Fatalf("status=%d location=%q", rr.Code, rr.Header().Get("Location"))
	}
	if _, err := s.FindBook(bookID); !errors.Is(err, store.ErrBookNotFound) {
		t.Errorf("livro ainda existe: %v", err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Errorf("EPUB original ainda existe: %v", err)
	}

	otherID, _ := seedStoredBook(t, s, outside)
	handler.Delete(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/books/2/delete", nil), otherID)
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("arquivo fora do diretório do estúdio foi apagado: %v", err)
	}

	missing := httptest.NewRecorder()
	handler.Delete(missing, httptest.NewRequest(http.MethodPost, "/books/99/delete", nil), 99)
	if missing.Code != http.StatusNotFound {
		t.Errorf("livro inexistente: status=%d", missing.Code)
	}
}

type blockingTranslator struct {
	started chan struct{}
}

func (b *blockingTranslator) TranslateBody(ctx context.Context, _, body string) (string, error) {
	select {
	case <-b.started:
	default:
		close(b.started)
	}
	<-ctx.Done()
	return "", ctx.Err()
}

func TestBooksDelete_stopsRunningTranslation(t *testing.T) {
	s := setupTestStore(t)
	translator := &blockingTranslator{started: make(chan struct{})}
	runner := pipeline.NewRunner(s, translator)
	handler := NewBooksHandler(setupTestViews(t), s, runner, testSite(), nil, cais.Config{}, t.TempDir())
	bookID, _ := seedStoredBook(t, s, "")
	runner.Start(bookID)
	select {
	case <-translator.started:
	case <-time.After(2 * time.Second):
		t.Fatal("tradução não iniciou")
	}

	rr := httptest.NewRecorder()
	handler.Delete(rr, httptest.NewRequest(http.MethodPost, "/books/1/delete", nil), bookID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status=%d", rr.Code)
	}
	if _, err := s.FindBook(bookID); !errors.Is(err, store.ErrBookNotFound) {
		t.Errorf("livro em tradução não apagou: %v", err)
	}
}
