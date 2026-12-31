package handlers

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/puppe1990/epub-translator/internal/epub"
)

func coverUploadBytes(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 6))
	img.Set(0, 0, color.RGBA{R: 30, G: 120, B: 200, A: 255})
	img.Set(3, 5, color.RGBA{R: 220, G: 80, B: 30, A: 255})
	var buffer bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 85})
	case "png":
		err = png.Encode(&buffer, img)
	default:
		t.Fatalf("formato desconhecido: %s", format)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func coverUploadRequest(t *testing.T, bookID int64, filename string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("cover", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/books/1/cover", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.SetPathValue("id", strconv.FormatInt(bookID, 10))
	return req
}

func TestBooksShow_offersCoverUploadForm(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, "")

	rr := httptest.NewRecorder()
	handler.Show(rr, httptest.NewRequest(http.MethodGet, "/books/1", nil), bookID)
	page := rr.Body.String()

	for _, want := range []string{
		`action="/books/1/cover"`,
		`enctype="multipart/form-data"`,
		`name="cover"`,
		`accept="image/jpeg,image/png"`,
		"Subir nova capa",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("página sem %q", want)
		}
	}
}

func TestBooksCoverUpload_storesPNGCoverAndReplacesDisplay(t *testing.T) {
	handler, s, _, booksDir := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, writeCoverEPUB(t, t.TempDir(), true))
	before := httptest.NewRecorder()
	handler.Show(before, httptest.NewRequest(http.MethodGet, "/books/1", nil), bookID)
	if !strings.Contains(before.Body.String(), `src="/books/1/cover?v=pt"`) {
		t.Fatal("antes do upload a página deveria mostrar a capa original")
	}
	custom := coverUploadBytes(t, "png")

	rr := httptest.NewRecorder()
	handler.UploadCover(rr, coverUploadRequest(t, bookID, "nova-capa.png", custom), bookID)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/books/1" {
		t.Fatalf("status = %d, Location = %q, body = %s", rr.Code, rr.Header().Get("Location"), rr.Body.String())
	}
	if _, err := os.Stat(customCoverPath(booksDir, bookID)); err != nil {
		t.Fatalf("arquivo da capa não foi salvo: %v", err)
	}

	coverRR := httptest.NewRecorder()
	handler.Cover(coverRR, coverRequest(bookID), bookID)
	if coverRR.Code != http.StatusOK {
		t.Fatalf("GET cover = %d, body = %s", coverRR.Code, coverRR.Body.String())
	}
	if ct := coverRR.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, queria image/png", ct)
	}
	if !bytes.Equal(coverRR.Body.Bytes(), custom) {
		t.Error("GET cover não devolveu a nova capa")
	}

	after := httptest.NewRecorder()
	handler.Show(after, httptest.NewRequest(http.MethodGet, "/books/1", nil), bookID)
	page := after.Body.String()
	if !strings.Contains(page, `src="/books/1/cover?v=`) || strings.Contains(page, `src="/books/1/cover?v=pt"`) {
		t.Errorf("página do livro não atualizou a versão da capa: %s", page)
	}

	home := httptest.NewRecorder()
	handler.Index(home, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(home.Body.String(), `src="/books/1/cover?v=`) || strings.Contains(home.Body.String(), `src="/books/1/cover?v=pt"`) {
		t.Error("estante não atualizou a versão da capa")
	}
}

func TestBooksCoverUpload_addsCoverToBookWithoutOriginalCover(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, writeCoverEPUB(t, t.TempDir(), false))
	custom := coverUploadBytes(t, "jpeg")

	rr := httptest.NewRecorder()
	handler.UploadCover(rr, coverUploadRequest(t, bookID, "capa.jpg", custom), bookID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}

	show := httptest.NewRecorder()
	handler.Show(show, httptest.NewRequest(http.MethodGet, "/books/1", nil), bookID)
	if !strings.Contains(show.Body.String(), `src="/books/1/cover?v=`) {
		t.Error("livro sem capa original deveria passar a mostrar a capa nova")
	}
	coverRR := httptest.NewRecorder()
	handler.Cover(coverRR, coverRequest(bookID), bookID)
	if coverRR.Code != http.StatusOK || !bytes.Equal(coverRR.Body.Bytes(), custom) {
		t.Errorf("GET cover = %d, bytes iguais=%v", coverRR.Code, bytes.Equal(coverRR.Body.Bytes(), custom))
	}
}

func TestBooksCoverUpload_rejectsNonImageAndKeepsOriginalCover(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, writeCoverEPUB(t, t.TempDir(), true))

	rr := httptest.NewRecorder()
	handler.UploadCover(rr, coverUploadRequest(t, bookID, "capa.txt", []byte("isto não é uma imagem")), bookID)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/books/1" {
		t.Fatalf("status = %d, Location = %q", rr.Code, rr.Header().Get("Location"))
	}

	coverRR := httptest.NewRecorder()
	handler.Cover(coverRR, coverRequest(bookID), bookID)
	if coverRR.Code != http.StatusOK || coverRR.Body.String() != testCoverBytes {
		t.Errorf("capa original foi alterada após upload inválido: code=%d body=%q", coverRR.Code, coverRR.Body.String())
	}
	if rr.Header().Get("Set-Cookie") == "" {
		t.Error("upload inválido deveria deixar mensagem de flash para o usuário")
	}
}

func TestBooksCoverUpload_unknownBookReturnsNotFound(t *testing.T) {
	handler, _, _, _ := newBooksHandler(t)
	rr := httptest.NewRecorder()
	handler.UploadCover(rr, coverUploadRequest(t, 99, "capa.png", coverUploadBytes(t, "png")), 99)
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, queria 404", rr.Code)
	}
}

func TestBooksDownload_embedsCustomCoverInRebuiltEPUB(t *testing.T) {
	handler, s, _, _ := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, writeCoverEPUB(t, t.TempDir(), true))
	custom := coverUploadBytes(t, "jpeg")
	upload := httptest.NewRecorder()
	handler.UploadCover(upload, coverUploadRequest(t, bookID, "capa.jpg", custom), bookID)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d, body = %s", upload.Code, upload.Body.String())
	}

	rr := httptest.NewRecorder()
	handler.Download(rr, httptest.NewRequest(http.MethodGet, "/books/1/download", nil), bookID)
	if rr.Code != http.StatusOK {
		t.Fatalf("download = %d", rr.Code)
	}
	reader, err := zip.NewReader(bytes.NewReader(rr.Body.Bytes()), int64(rr.Body.Len()))
	if err != nil {
		t.Fatalf("resposta não é zip: %v", err)
	}
	_ = reader
	rebuilt := filepath.Join(t.TempDir(), "baixado.epub")
	if err := os.WriteFile(rebuilt, rr.Body.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	data, mime, err := epub.Cover(rebuilt)
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/jpeg" || !bytes.Equal(data, custom) {
		t.Errorf("EPUB baixado sem a capa nova: mime=%q iguais=%v", mime, bytes.Equal(data, custom))
	}
}

func TestBookCoverForExport_prefersCustomCover(t *testing.T) {
	handler, s, _, booksDir := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, writeCoverEPUB(t, t.TempDir(), true))
	custom := coverUploadBytes(t, "png")
	rr := httptest.NewRecorder()
	handler.UploadCover(rr, coverUploadRequest(t, bookID, "capa.png", custom), bookID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d", rr.Code)
	}

	book, err := s.FindBook(bookID)
	if err != nil {
		t.Fatal(err)
	}
	data, mime, err := bookCoverForExport(booksDir, book)
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/png" || !bytes.Equal(data, custom) {
		t.Errorf("exportação usou capa errada: mime=%q iguais=%v", mime, bytes.Equal(data, custom))
	}
}

func TestBooksDelete_removesCustomCoverFile(t *testing.T) {
	handler, s, _, booksDir := newBooksHandler(t)
	bookID, _ := seedStoredBook(t, s, writeCoverEPUB(t, t.TempDir(), true))
	upload := httptest.NewRecorder()
	handler.UploadCover(upload, coverUploadRequest(t, bookID, "capa.png", coverUploadBytes(t, "png")), bookID)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d", upload.Code)
	}
	coverPath := customCoverPath(booksDir, bookID)
	if _, err := os.Stat(coverPath); err != nil {
		t.Fatalf("capa não salva antes do delete: %v", err)
	}

	deleteRR := httptest.NewRecorder()
	handler.Delete(deleteRR, httptest.NewRequest(http.MethodPost, "/books/1/delete", nil), bookID)
	if deleteRR.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d", deleteRR.Code)
	}
	if _, err := os.Stat(coverPath); !os.IsNotExist(err) {
		t.Errorf("arquivo de capa sobrou após excluir livro: %v", err)
	}
}

var _ = io.Discard
