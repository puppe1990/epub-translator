package app

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/puppe1990/amarra-cais/pkg/cais"

	"github.com/puppe1990/epub-translator/internal/pipeline"
	"github.com/puppe1990/epub-translator/internal/store"
)

type apiFakeTranslator struct{}

func (apiFakeTranslator) TranslateBody(_ context.Context, _, body string) (string, error) {
	return body, nil
}

func newAPITestApp(t *testing.T, cfg cais.Config) http.Handler {
	t.Helper()
	s, err := store.NewSQLiteStore(":memory:", "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	a, err := New(cfg, Deps{
		Views:     testViews(t),
		Store:     s,
		Runner:    pipeline.NewRunner(s, apiFakeTranslator{}),
		BooksDir:  t.TempDir(),
		StaticDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return a.Handler()
}

func postMultipartWithBearer(t *testing.T, handler http.Handler, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("target_language", "pt-BR")
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestAPIRoutes_requireBearerAndSkipCSRFForValidToken(t *testing.T) {
	handler := newAPITestApp(t, cais.Config{
		Env:        "test",
		AdminToken: "secret-token",
		AppURL:     "https://translate.example.com",
	})

	// Sem Bearer (ou com Bearer errado), o CSRF barra o POST antes do AdminAuth;
	// em GET (método seguro) quem barra é o AdminAuth, com 401.
	if rr := postMultipartWithBearer(t, handler, "/api/v1/books", ""); rr.Code != http.StatusForbidden {
		t.Errorf("sem token: status = %d", rr.Code)
	}
	if rr := postMultipartWithBearer(t, handler, "/api/v1/books", "wrong"); rr.Code != http.StatusForbidden {
		t.Errorf("token errado: status = %d", rr.Code)
	}
	anonymousGet := httptest.NewRecorder()
	handler.ServeHTTP(anonymousGet, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if anonymousGet.Code != http.StatusUnauthorized {
		t.Errorf("GET sem token: status = %d", anonymousGet.Code)
	}
	rr := postMultipartWithBearer(t, handler, "/api/v1/books", "secret-token")
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("token certo deveria chegar ao handler (422), status = %d body = %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"ok":false`) || !strings.Contains(rr.Body.String(), "anexe um arquivo .epub") {
		t.Errorf("resposta = %s", rr.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	me := httptest.NewRecorder()
	handler.ServeHTTP(me, req)
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"ok":true`) || !strings.Contains(me.Body.String(), "epub-translator") {
		t.Errorf("me: status = %d body = %s", me.Code, me.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/books", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	books := httptest.NewRecorder()
	handler.ServeHTTP(books, req)
	if books.Code != http.StatusOK || !strings.Contains(books.Body.String(), `"books":[]`) {
		t.Errorf("books: status = %d body = %s", books.Code, books.Body.String())
	}
}

func TestAPIRoutes_devBearerSkipsCSRFWithoutAdminToken(t *testing.T) {
	handler := newAPITestApp(t, cais.Config{Env: "development", AppURL: "https://translate.example.com"})

	rr := postMultipartWithBearer(t, handler, "/api/v1/books", "local-dev-token")
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("dev com bearer: status = %d body = %s", rr.Code, rr.Body.String())
	}
	if rr := postMultipartWithBearer(t, handler, "/api/v1/books", ""); rr.Code != http.StatusForbidden {
		t.Errorf("dev sem bearer deveria cair no CSRF (403), status = %d", rr.Code)
	}
}

func TestAPIBearerAccepted(t *testing.T) {
	cases := []struct {
		name   string
		cfg    cais.Config
		header string
		want   bool
	}{
		{"dev sem admin token aceita bearer", cais.Config{Env: "development"}, "Bearer qualquer", true},
		{"dev sem header rejeita", cais.Config{Env: "development"}, "", false},
		{"prod sem admin token rejeita", cais.Config{Env: "production"}, "Bearer qualquer", false},
		{"prod compara token", cais.Config{Env: "production", AdminToken: "s3cr3t"}, "Bearer s3cr3t", true},
		{"prod rejeita token errado", cais.Config{Env: "production", AdminToken: "s3cr3t"}, "Bearer outro", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/books", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			if got := apiBearerAccepted(tc.cfg)(req); got != tc.want {
				t.Errorf("apiBearerAccepted = %v, esperado %v", got, tc.want)
			}
		})
	}
}
