package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/store"
)

func seedLibraryBooks(t *testing.T, s store.Store, titles []string) {
	t.Helper()
	for _, title := range titles {
		_, err := s.CreateBook(models.Book{
			Title: title, Author: "Autora", SourceLanguage: "en",
			TargetLanguage: "pt-BR", Filename: "livro.epub",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestBooksIndex_paginatesLibraryFivePerPage(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	titles := []string{"Alfa", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot"}
	seedLibraryBooks(t, s, titles)
	newest := titles[5]
	oldest := titles[0]

	rr := httptest.NewRecorder()
	handler.Index(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	page := rr.Body.String()

	if got := strings.Count(page, `class="library-row"`); got != 5 {
		t.Fatalf("linhas na estante = %d, queria 5", got)
	}
	if !strings.Contains(page, "6 livros no estúdio") {
		t.Error("cabeçalho deveria contar os 6 livros")
	}
	if !strings.Contains(page, newest) {
		t.Errorf("página 1 deveria ter o mais recente %q", newest)
	}
	if strings.Contains(page, oldest) {
		t.Errorf("página 1 não deveria ter o 6º livro %q", oldest)
	}
	if !strings.Contains(page, `href="/?page=2"`) {
		t.Error("faltou o link da página 2")
	}
	if !strings.Contains(page, `aria-label="Paginação da estante"`) {
		t.Error("faltou o nav da paginação")
	}
}

func TestBooksIndex_secondLibraryPageShowsRemainder(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	titles := []string{"Alfa", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot"}
	seedLibraryBooks(t, s, titles)

	rr := httptest.NewRecorder()
	handler.Index(rr, httptest.NewRequest(http.MethodGet, "/?page=2", nil))
	page := rr.Body.String()

	if got := strings.Count(page, `class="library-row"`); got != 1 {
		t.Fatalf("linhas na página 2 = %d, queria 1", got)
	}
	if !strings.Contains(page, titles[0]) {
		t.Errorf("página 2 deveria ter o mais antigo %q", titles[0])
	}
	if strings.Contains(page, titles[5]) {
		t.Errorf("página 2 não deveria ter o mais recente %q", titles[5])
	}
	if !strings.Contains(page, `href="/?page=1"`) {
		t.Error("faltou o link de voltar à página 1")
	}
	if !strings.Contains(page, "Página 2 de 2") {
		t.Error("faltou o status da página 2")
	}
}

func TestBooksIndex_hidesPagerWhenLibraryFitsOnePage(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	seedLibraryBooks(t, s, []string{"Alfa", "Bravo", "Charlie", "Delta", "Echo"})

	rr := httptest.NewRecorder()
	handler.Index(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	page := rr.Body.String()

	if got := strings.Count(page, `class="library-row"`); got != 5 {
		t.Fatalf("linhas na estante = %d, queria 5", got)
	}
	if strings.Contains(page, `aria-label="Paginação da estante"`) {
		t.Error("paginação não deveria aparecer com 5 livros")
	}
	if !strings.Contains(page, "5 livros no estúdio") {
		t.Error("cabeçalho deveria contar os 5 livros")
	}
}

func TestPaginateLibrary_clampsInvalidPage(t *testing.T) {
	books := make([]bookView, 6)
	for i := range books {
		books[i].Title = []string{"Alfa", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot"}[i]
	}
	cases := []struct {
		raw  string
		page int
		n    int
	}{
		{"", 1, 5},
		{"0", 1, 5},
		{"abc", 1, 5},
		{"-3", 1, 5},
		{"2", 2, 1},
		{"99", 2, 1},
	}
	for _, tc := range cases {
		got := paginateLibrary(books, tc.raw)
		if got.Page != tc.page || len(got.Books) != tc.n || got.BookCount != 6 {
			t.Errorf("page %q = página %d len %d count %d, queria %d %d 6",
				tc.raw, got.Page, len(got.Books), got.BookCount, tc.page, tc.n)
		}
	}
}
