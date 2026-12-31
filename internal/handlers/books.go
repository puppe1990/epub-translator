package handlers

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/puppe1990/amarra-cais/pkg/amarra/stream"
	"github.com/puppe1990/amarra-cais/pkg/amarra/view"
	"github.com/puppe1990/amarra-cais/pkg/cais"
	"github.com/puppe1990/amarra-cais/pkg/cais/flash"
	"github.com/puppe1990/amarra-cais/pkg/cais/httpx"
	"github.com/puppe1990/amarra-cais/pkg/cais/i18n"
	"github.com/puppe1990/amarra-cais/pkg/cais/meta"

	"github.com/puppe1990/epub-translator/internal/models"
	"github.com/puppe1990/epub-translator/internal/pipeline"
	"github.com/puppe1990/epub-translator/internal/store"
)

var targetLanguages = []string{"pt-BR", "en", "es", "fr", "de", "it"}

type BooksHandler struct {
	views    *view.Renderer
	store    store.Store
	runner   *pipeline.Runner
	site     meta.Site
	catalog  *i18n.Catalog
	cfg      cais.Config
	booksDir string
}

func NewBooksHandler(views *view.Renderer, s store.Store, runner *pipeline.Runner,
	site meta.Site, catalog *i18n.Catalog, cfg cais.Config, booksDir string) *BooksHandler {
	return &BooksHandler{views: views, store: s, runner: runner, site: site, catalog: catalog, cfg: cfg, booksDir: booksDir}
}

func (h *BooksHandler) Index(w http.ResponseWriter, r *http.Request) {
	books, err := h.store.ListBooks()
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	h.renderHome(w, r, h.bookViewsWithCovers(books), "", http.StatusOK)
}

func (h *BooksHandler) renderHome(w http.ResponseWriter, r *http.Request, books []bookView, errMsg string, status int) {
	paged := paginateLibrary(books, r.URL.Query().Get("page"))
	writeView(w, r, h.views, h.cfg, "app", "home", amarraData(r, h.site, map[string]any{
		"Title":      "Traduzir EPUB",
		"ActiveNav":  "home",
		"Books":      paged.Books,
		"BookCount":  paged.BookCount,
		"Page":       paged.Page,
		"TotalPages": paged.TotalPages,
		"HasPrev":    paged.HasPrev,
		"HasNext":    paged.HasNext,
		"PrevPage":   paged.PrevPage,
		"NextPage":   paged.NextPage,
		"Languages":  targetLanguages,
		"Error":      errMsg,
	}), status)
}

// Upload recebe o EPUB, valida lendo o zip, cria o livro com um capítulo por
// documento XHTML e dispara a tradução — o retry depois é por capítulo.
func (h *BooksHandler) Upload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		h.uploadError(w, r, "envio inválido: "+err.Error())
		return
	}
	file, header, err := r.FormFile("epub")
	if err != nil {
		h.uploadError(w, r, "anexe um arquivo .epub")
		return
	}
	defer func() { _ = file.Close() }()
	book, err := ingestEPUB(h.store, h.runner, h.booksDir, header.Filename, allowedLanguage(r.FormValue("target_language")), file, header.Size)
	if err != nil {
		var invalid *invalidUploadError
		if errors.As(err, &invalid) {
			h.uploadError(w, r, invalid.Error())
			return
		}
		httpx.ServerError(w, err, h.cfg)
		return
	}
	flash.Set(w, "notice", fmt.Sprintf("EPUB enviado com %d capítulos — tradução em andamento.", book.TotalChapters), h.cfg.CookieSecure())
	http.Redirect(w, r, fmt.Sprintf("/books/%d", book.ID), http.StatusSeeOther)
}

func (h *BooksHandler) uploadError(w http.ResponseWriter, r *http.Request, message string) {
	books, err := h.store.ListBooks()
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	h.renderHome(w, r, h.bookViewsWithCovers(books), message, http.StatusUnprocessableEntity)
}

func allowedLanguage(requested string) string {
	for _, language := range targetLanguages {
		if strings.EqualFold(requested, language) {
			return language
		}
	}
	return "pt-BR"
}

func (h *BooksHandler) Show(w http.ResponseWriter, r *http.Request, id int64) {
	book, err := h.store.FindBook(id)
	if errors.Is(err, store.ErrBookNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	chapters, err := h.store.ListChapters(id)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	filter := parseChapterListFilter(r.URL.Query())
	progress, list, err := RenderBookFragments(book, chapters, filter)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	actions, err := RenderBookActions(book, meta.ForRequest(h.site, r).CSRFToken)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}

	writeView(w, r, h.views, h.cfg, "app", "book", amarraData(r, h.site, map[string]any{
		"Title":           book.Title,
		"ActiveNav":       "home",
		"Book":            h.withCoverInfo(newBookView(book)),
		"FilterQuery":     filter.query(),
		"ProgressHTML":    template.HTML(progress),
		"ChapterListHTML": template.HTML(list),
		"ActionsHTML":     template.HTML(actions),
	}), http.StatusOK)
}

// Retry dispara a fila do livro; RetryChapter devolve o capítulo falho ou
// já traduzido para a fila antes de disparar — a chamada continua sendo por capítulo.
func (h *BooksHandler) Retry(w http.ResponseWriter, r *http.Request, id int64) {
	if _, err := h.store.FindBook(id); err != nil {
		http.NotFound(w, r)
		return
	}
	if h.runner.Start(id) {
		flash.Set(w, "notice", "Traduzindo pendentes e retentando falhas…", h.cfg.CookieSecure())
	} else {
		flash.Set(w, "notice", "Este livro já está traduzindo.", h.cfg.CookieSecure())
	}
	http.Redirect(w, r, fmt.Sprintf("/books/%d", id), http.StatusSeeOther)
}

func (h *BooksHandler) RetryChapter(w http.ResponseWriter, r *http.Request) {
	bookID, chapterID, ok := bookChapterIDs(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	chapter, err := h.store.FindChapter(chapterID)
	if err != nil || chapter.BookID != bookID {
		http.NotFound(w, r)
		return
	}
	if err := h.store.ResetChapter(chapterID); err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	h.runner.StartPreferred(bookID, chapterID)
	flash.Set(w, "notice", fmt.Sprintf("Capítulo %d marcado para retry.", chapter.Position), h.cfg.CookieSecure())
	http.Redirect(w, r, fmt.Sprintf("/books/%d", bookID), http.StatusSeeOther)
}

// Download reconstrói o EPUB com os capítulos já traduzidos; o que ainda não
// foi traduzido sai no idioma original.
func (h *BooksHandler) Download(w http.ResponseWriter, r *http.Request, id int64) {
	book, err := h.store.FindBook(id)
	if errors.Is(err, store.ErrBookNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	raw, err := rebuildTranslatedEPUB(h.store, book, h.booksDir)
	if err != nil {
		httpx.ServerError(w, err, h.cfg)
		return
	}
	writeAttachment(w, "application/epub+zip", downloadFilename(book), raw)
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func downloadFilename(book models.Book) string {
	slug := strings.Trim(slugRE.ReplaceAllString(strings.ToLower(book.Title), "-"), "-")
	if slug == "" {
		slug = fmt.Sprintf("book-%d", book.ID)
	}
	return fmt.Sprintf("%s-%s.epub", slug, strings.ToLower(book.TargetLanguage))
}

// Events morfa #book-progress e #chapter-list enquanto a tradução roda — a
// página não precisa recarregar nem fazer polling próprio.
func (h *BooksHandler) Events(w http.ResponseWriter, r *http.Request, id int64) {
	stream.RelaySSE(w)
	var lastProgress, lastActions string
	var lastChapters []models.Chapter
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			book, err := h.store.FindBook(id)
			if err != nil {
				return
			}
			chapters, err := h.store.ListChapters(id)
			if err != nil {
				continue
			}
			progress, list, err := RenderBookFragments(book, chapters, parseChapterListFilter(r.URL.Query()))
			if err != nil {
				continue
			}
			if progress != lastProgress {
				_ = stream.WriteOp(w, stream.Op{Kind: "morph", Target: "book-progress", HTML: progress})
				lastProgress = progress
			}
			if !slices.Equal(chapters, lastChapters) {
				_ = stream.WriteOp(w, stream.Op{Kind: "morph", Target: "chapter-list", HTML: list})
				lastChapters = chapters
			}
			// Only the active clock changes each tick; avoid retransmitting the
			// entire chapter table merely to advance its elapsed time.
			for _, chapter := range chapters {
				if chapter.Status == "running" && chapter.StartedAt != "" {
					_ = stream.WriteOp(w, stream.Op{Kind: "morph", Target: fmt.Sprintf("chapter-time-%d", chapter.ID), HTML: chapterDurationLabel(chapter, time.Now())})
				}
			}
			actions, err := RenderBookActions(book, meta.ForRequest(h.site, r).CSRFToken)
			if err == nil && actions != lastActions {
				_ = stream.WriteOp(w, stream.Op{Kind: "morph", Target: "book-actions", HTML: actions})
				lastActions = actions
			}
			_ = stream.Flush(w)
		}
	}
}
