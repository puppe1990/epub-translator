# epub-translator — AI Conventions

Primary reader is often an LLM agent. Prefer small greps, small modules, and headless tests.

## Domínio: EPUB → tradução por capítulo

App de upload: recebe um EPUB, traduz **documento XHTML por documento** (cada um é um capítulo retentável) e entrega o EPUB traduzido no download. Nada de chamada única para o livro inteiro — o retry é granular por capítulo.

| Peça          | Onde                        | Contrato                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ------------- | --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Parse/Rebuild | `internal/epub/`            | `Parse` lê zip → título/autor/idioma + documentos (spine + nav) com o miolo de `<body>`; `Rebuild` copia o zip trocando só os corpos traduzidos e o `dc:language`; doc sem texto é descartado no parse                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| Provedor      | `internal/translate/`       | `Client` fala `/chat/completions` OpenAI-compatível (`Timeout` 10 min: NIM DeepSeek só manda headers no fim da geração); Riva e Gemini mascaram tags (`mask.go`) e o `keepIfDropped` recoloca qualquer tag cujo placeholder o modelo omitiu (`<a>`, `</p>`, …); Gemini fatia em 12000 (saída 64k); DeepSeek NIM em 6000 (gateway 504 ~4 min em completion buffered); `ValidateBody` exige sequência de tags idêntica (normalizada), texto traduzido (legendas de 1–3 palavras, só nome, podem ficar iguais), proporção 0.3–2.5, sem preâmbulo e sem capítulo misturado (eco do original + tradução; INDEX de `<p>` curtos, notas/bibliografia densas em citações — `referenceDense` —, comentários HTML e o miolo de `<code>`/`<pre>` ficam de fora); `Service` retenta com lembrete (3 tentativas), exceto overflow de contexto e 503/`no upstreams` (OpenRouter Flint/Recursive sem GPU — não é tradução inválida) |
| Config        | `internal/translator/`      | `Presets` (openai/gemini/groq/nvidia/openrouter/custom, base fixa); `Resolve` = perfil ativo exclusivo com chave própria (tabela `providers`); legado `translate_*`/env só sem perfil ativo; `Configured` resolve a cada chamada (trocar provedor em /settings vale no próximo capítulo)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Pipeline      | `internal/pipeline/`        | `Runner` roda um goroutine por livro, fila = `pending`+`failed` em ordem; `StartPreferred` fura a fila no Retentar da linha; grava `running`/`done`/`failed` (attempts, error) por capítulo; `Wait` para testes/shutdown; `Drain` no SIGTERM cancela o HTTP do capítulo no ar, devolve `running` → `pending` e **não** PauseBook (livro segue `translating`); `ResumeInterrupted` no boot retoma `translating` (não `paused`/`pending`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Store         | `internal/store/`           | migrations `002_translator.sql` (`settings`, `books`, `chapters` com UNIQUE book_id+doc_path), `003_providers.sql` (`providers`, migra a config legada p/ perfil `custom`) e `005_source_tokens.sql` (`source_tokens` cl100k, backfill na abertura); `ListChapters` não carrega `source_text`; `ListChapterBodies` carrega corpos para o PDF; `ChapterTranslations` alimenta o rebuild; `ResetRunningChapters` devolve `running` à fila sem mexer no status do livro                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| Export        | `internal/export/`          | PDF A4 (`go-pdf/fpdf` + Source Serif 4): capa do zip quando JPEG/PNG, capítulos com corpo traduzido se `done` senão original; imagens internas ficam de fora                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| Handlers      | `internal/handlers/`        | `books.go` (upload multipart 64 MB, show, retry, retry por capítulo, download, SSE); `books_pdf.go` (`GET /books/{id}/pdf`); `book_delete.go` (`POST /books/{id}/delete`: pausa o runner, apaga livro+capítulos e o EPUB em `booksDir`); `chapter_preview.go` (GET preview original/traduzido; header `X-Chapter-Preview: dialog` = fragmento da modal); `chapter_status_filter.go` (`?status=` / `?provider=` / `?model=` na listagem; SSE herda o query); `settings.go` (salvar/mascarar/testar chave); `fragments.go` é a **fonte única** do HTML de `#book-progress`/`#chapter-list`/`#book-actions` (o SSE morfa esse HTML). A modal de exclusão fica fora de `#book-actions` (home + página do livro, `amarra-hook="dialog"`)                                                                                                                                                                                  |
| API JSON      | `internal/handlers/api*.go` | `/api/v1` para CLI/MCP: Bearer `ADMIN_TOKEN` (`middleware.Protect`, fora da sessão; CSRF dispensado por `middleware.BearerAPI("/api/v1/", apiBearerAccepted)` em `app.go`), envelope `{ok,data}` / `{ok:false,error:{message}}`. `api.go` (envelope, tipos, `Me`), `api_books.go` (lista/show/retry/pause/delete/retry capítulo), `api_upload.go` (multipart reusa `ingestEPUB`), `api_download.go` (reusa `rebuildTranslatedEPUB`/`buildTranslatedPDF`). Sem `source_text`/`translated_text`/`source_path` no JSON. Testes `api*_test.go` + `internal/app/api_routes_test.go` (proteção e CSRF com Bearer). Cliente CLI/MCP em `ferramentas/epub-translator-mcp`.                                                                                                                                                                                                                                                   |
| SSE           | `internal/app/app.go`       | `WriteTimeout: 0` no servidor — stream de progresso é long-lived; mudar isso derruba o morph a cada 30s                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |

- Upload grava o EPUB em `data/books/book-*.epub` e aponta `books.source_path`; nunca sirva esse caminho direto — download é sempre reconstruído.
- **Auth**: o estúdio é privado — `routes.go` embrulha tudo em `RequireAuth("/login")` (públicos: `/login`, `/static`, `/health`; `/jobs` segue localhost-only). O usuário admin nasce do seed `ADMIN_EMAIL`/`ADMIN_PASSWORD` no boot (`store.seedAdminFromEnv`, `is_admin=1`, nunca sobrescreve senha existente); cadastro é fechado e a senha troca em `/settings` (POST `/settings/password`).
- **Capa**: `GET /books/{id}/cover` serve primeiro a capa nova enviada pelo usuário (`POST /books/{id}/cover`, multipart `cover`, JPG/PNG até 8 MB, arquivo `data/books/book-{id}-cover`); sem ela, extrai a imagem do OPF direto do zip original (EPUB3 `cover-image` → `<meta name="cover">` → nome com "cover" → página cover.xhtml com `<img>`). `cover?v=<mtime>` quebra o cache depois do upload; `epub.HasCover` decide entre a imagem e o placeholder verde no card e no cabeçalho. A capa nova vale para a estante, a página do livro, o PDF e o EPUB traduzido (`epub.RebuildWithCover`: substitui a capa JPEG/PNG existente convertendo o formato quando preciso ou injeta `cover-image`/`<meta name="cover">` no OPF quando o EPUB não tem capa). O delete do livro apaga também o arquivo da capa.
- **Metadados da execução**: migração `004_chapter_execution.sql` salva `provider`, `model`, `started_at`, `finished_at` e `duration_ms` por capítulo. `Configured.Prepare` congela a mesma configuração usada pela requisição. Dados representam a última execução, sem inventar histórico legado; o relógio ativo atualiza só `#chapter-time-{id}` por SSE.
- **Pausa**: `Runner.Pause` cancela o contexto e espera o término da execução; `PauseBook` devolve apenas o capítulo em execução à fila e persiste `books.status=paused`, sem contar falha. Os controles (`#book-actions`) acompanham a pausa por SSE. O cliente vendorizado preserva `MessageEvent.lastEventId` como alvo; `tests/stream.test.cjs` protege esse contrato (rodado por `make ci`). Depois de `amarra-cais pwa`, reaplicar o patch em `web/static/js/amarra.js`. Regras extras do SW (precache de CSS/workspace + bypass de `/download` e `/pdf`) ficam em `web/sw.custom.js`.
- **Deploy / SIGTERM**: `App.RunContext` chama `Runner.Drain` (2s) **antes** de fechar o SQLite. Drain não é pausa do usuário — o livro permanece `translating` para o próximo boot retomar. systemd golang `TimeoutStopSec=15`; o shutdown HTTP antigo (5s no SSE) saía `context deadline exceeded` / exit 1 e matava o `TranslateBody` no ar.
- Erros do provedor viram `chapters.error` (texto na tabela) e **não** derrubam os outros capítulos; o livro fica `failed` se algum capítulo falhou.
- O scaffold blank não registra `POST /locale`; o `locale-toggle` foi removido do layout (UI pt-only, idioma de destino é por upload).
- Fixtures de teste de EPUB são montadas em código (`archive/zip`) — ver `internal/epub/epub_test.go` e `internal/handlers/books_test.go`.

## Rule #1: TDD is mandatory

Before writing production code:

1. Write the test (`*_test.go`)
2. Run focused: `go test ./... -v -run TestName`
3. Confirm it **fails** for the right reason
4. Write the **minimal** code to pass
5. Run `amarra-cais test`

## Clean code for agents

| Priority | Rule                                                                                                   |
| -------- | ------------------------------------------------------------------------------------------------------ |
| 1        | **Small units** — functions ~4–20 lines; files target 200–300 lines, hard cap ~500                     |
| 2        | **SRP** — one reason to change per file/package                                                        |
| 3        | **Greppable names** — unique domain nouns; avoid `data`, `handler`, `Manager`, `util` as primary names |
| 4        | **Comments = WHY** — security, SQLite, CSRF/cookie, Drive vs full HTML. No narrating WHAT              |
| 5        | **Inject deps** — handlers take `Store`, `*view.Renderer`, `cais.Config` via constructor               |
| 6        | **Early returns** — max ~2 nesting levels                                                              |
| 7        | **Errors with values** — `fmt.Errorf("...: %w", err)`                                                  |
| 8        | **Headless tests** — SQLite `:memory:`; no manual seed for unit tests                                  |

## Demo data

Seeds and fixtures come from `pkg/cais/fakedata` (`Name`, `Title`, `Email`, `Sentence`, `URL`, `Date`) — `fakedata.Seed(42)` pins a reproducible sequence for tests.

## Layout

| Path                        | Responsibility                 |
| --------------------------- | ------------------------------ |
| `cmd/server/`               | Entry point                    |
| `internal/app/`             | Bootstrap, `registerRoutes`    |
| `internal/handlers/`        | HTTP handlers (`view.Write`)   |
| `internal/store/`           | SQLite + migrations            |
| `internal/export/`          | PDF A4 (fpdf + Source Serif 4) |
| `internal/models/`          | Domain structs                 |
| `web/templates/layouts/`    | Amarra layout (`#amarra-main`) |
| `web/templates/pages/`      | HTML pages                     |
| `web/templates/components/` | App component overrides        |
| `web/static/`               | CSS, `amarra.js`, PWA          |

Patch markers (do not remove): `registerRoutes`, `Close() error`, `<!-- cais:nav -->`, `// cais:live-views`.

## Amarra HTML

Handlers render HTML via `view.Write`:

```go
view.Write(w, r, h.views, view.Page{
  Layout: "app",
  Name:   "dashboard",
  Data: map[string]any{
    "Title":     h.catalog.T("dashboard.title"),
    "Site":      meta.ForRequest(h.site, r),
    "CSRFToken": csrf.TokenFromRequest(r),
    "Flash":     flashMsg,
  },
}, h.cfg)

// Validation — same page, status 422, `.Errors` on inputs
// Flash on redirect — cais cookie API only
flash.Set(w, "notice", "Saved!", cfg.CookieSecure())
http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
```

Pages define a content block plus kit tags `<.form>` / `<.input>` / `<.button>` / `<.flash />` / `<.locale-toggle />`.
Kit attributes interpolate: `<.stat label="Potência" value="{{ .Power }} kWp" />` renders `5 kWp`; a control action in an attribute value fails at boot.
Templates load once at boot (`view.Load`): `layouts/*.html`; `pages/*.html` plus `pages/*/*.html` — `pages/blog/post.html` is `view.Page{Name: "blog/post"}`; `partials/*.html` and `components/*.html` are **flat only** (a nested partial never loads), and an unknown `<.x>` fails at boot.
Designed 404: register `r.NotFound(handler)` in `internal/app/routes.go` — it also serves path params that fail to parse (`IntParam`, `StringParam`); render with `writeView(..., http.StatusNotFound)`.
Drive morphs `#amarra-main` by default — plain links/forms and `linkTo` need no attribute; opt out with `data-amarra-skip` (#31). Do not check `HX-Request`.
Session-state forms (login, signup, logout) must change the `data-amarra-shell` marker on `<body>` — the layout emits `auth`/`app` from `.Site.LoggedIn`. Drive compares it with the response and does a full navigation instead of leaving the signed-in page inside the anonymous shell (#249).
Fullbleed pages (own header/footer/sidebar, e.g. marketing landing): Drive only swaps `#amarra-main`, so page-owned chrome outside it goes stale on Drive navigation — keep that chrome **inside** `#amarra-main` (wrap the whole page; the layout emits no chrome for those pages via `ActiveNav`/a second layout, #66). Escape hatch: `data-amarra-skip` (#31).
Inline page scripts run on a full page load only — they do **not** re-run on a Drive morph into that page (idiomorph does not execute injected `<script>`, and the per-request CSP nonce makes re-running unsafe, #325). Put behavior that must survive Drive navigation in a static script loaded by the layout (`web/static/js/*.js`). A node with the same `id` in both responses is the same DOM node after a morph: JS listeners and expando properties survive, while `value`/attributes come from the new HTML and JS-only `data-*` attributes are removed. Do not use `dataset.ready` as an init guard — the morph deletes the attribute. Prefer event delegation on `document` registered once behind a `window` flag, or tear down before re-init (`removeEventListener`, `disconnect`, `cloneNode`); never re-run `addEventListener` on the reused node, and reinit on `amarra:morphed` only after teardown (#369).
Password fields: `<.password name="password" />` kit (eye toggle overlaid inside the field via `cais-password-wrap`; wired to `amarra-hook="password"`; `fieldPassword` stays as the Go form-builder path).
Shipped hooks: `bulk` (select-all: `amarra-hook="bulk"` + `data-amarra-bulk-all`/`-row`/`-bar`), `clipboard`, `dialog` (native `<dialog>` via `amarra-hook="dialog"` + `data-amarra-dialog-open`/`-target`/`-close`; `<.modal>` renders the target), `dropdown` (row actions: `amarra-hook="dropdown"` + `data-amarra-dropdown-button`/`-menu`), `nav` (re-sync active link after Drive morph: `amarra-hook="nav"` + `data-amarra-nav-on`/`-off` on the container), `password`, `reveal` (client show/hide, no Drive round-trip), `select` (search-by-default combobox: the native `<select>` stays for value/`required`/iOS but is clipped, and a trigger + filtered listbox is injected, writing the choice back and firing `change`; kit `<.select>`/`fieldSelect` emit `amarra-hook="select"` and bare `<select>` is auto-enhanced, while an explicit `amarra-hook` keeps it native; coarse pointers keep the OS picker; opt out with `data-amarra-select-search="false"`), `sidebar` (`amarra-hook="sidebar"` on the drawer button + `data-amarra-sidebar-target="#amarra-nav"`: toggles `data-amarra-sidebar-open` on the panel, `aria-expanded`, Esc and outside-click close), `theme` (`html.light` + `localStorage["amarra-theme"]`, per-element via `data-amarra-theme-key` / `-class` / `-color` / `-on-label` / `-off-label`).
The scaffold ships the toggle in the sidebar and the palette in CSS variables (`input.css`: `--amarra-ink`/`-foam`/`-copper`/`-tide`, `:root` dark + `html.light`), read by `tailwind.config.js` as `rgb(var(--amarra-*) / <alpha-value>)` — re-theme through the variables so every kit class follows both themes (#258). `tailwind.config.js` also scans `web/static/css/kit-classes.txt` plus the shipped kit inside the Go module (`shippedKitContent()` via `go list -m`); keep both, or Tailwind prunes kit-only utilities when the module is not on disk yet and input/button/flash render unstyled (#372, #391).
Theme FOUC snippet belongs in the layout `<head>` before CSS:

```html
<script nonce="{{ .CSPNonce }}">
  try {
    if (localStorage.getItem("amarra-theme") === "light")
      document.documentElement.classList.add("light");
  } catch (e) {}
</script>
```

`view.Write` injects `.CSPNonce` into `map[string]any` data. Inline `<script>` needs `nonce="{{ .CSPNonce }}"`; unsigned inline is `CSP_SCRIPT_SRC='unsafe-inline'` (#263).

Parse bodies with `httpx.ParseFormOrJSON`.

## Auth, CSRF, flash

- Session middleware: `LoadSession` + `Flash` + `CSRF(cfg)`
- Protect routes: `middleware.RequireAuth("/login")` / `RequireAuthFunc`
- CSRF: double-submit cookie `cais_csrf` + form field or `X-CSRF-Token`
- Flash: **only** `flash.Set` + read via `flash.MessageFromRequest`
- Dev demo user (when seeded): `demo@example.com` / `password`
- Admin de verdade: seed `ADMIN_EMAIL`/`ADMIN_PASSWORD` no boot; login em `/login`, saída em `POST /logout`, troca de senha em `/settings`

## New page / resource

```bash
amarra-cais g handler settings     # handler + test + web/templates/pages/settings.html + route
amarra-cais g page about           # HTML page only
amarra-cais g component input      # override a kit component with its shipped markup (--list shows them)
amarra-cais g resource bookmark --fields title:string,url:url,notes:text?
amarra-cais g model tag --fields name:string
amarra-cais g migration add_notes
amarra-cais g live counter         # WebSocket Live view + /live/counter
amarra-cais g stream chat --live   # chat with Live WS (SSE is the default)
amarra-cais g auth                 # if app was --blank/--minimal
amarra-cais db migrate
```

Or by hand:

1. Go test in `internal/handlers/`
2. HTML page in `web/templates/pages/`
3. Handler + route in `internal/app/routes.go`

## Commands

```bash
amarra-cais install          # npm + go mod tidy (+ Tailwind build)
amarra-cais dev              # air + tailwind watch
amarra-cais test             # go test ./...
make ci                     # test + lint + format-check
amarra-cais doctor [--mobile]
amarra-cais routes
amarra-cais db migrate | status | rollback | seed
amarra-cais jobs work | status
```

`GET /jobs` — localhost queue dashboard (heartbeats, retry/discard, prune, `?kind=`). Production: SSH tunnel.

## Do not

- Parse templates per request (`view.Load` once at boot)
- Use inline CSS (Tailwind classes)
- Mock the database (use SQLite `:memory:`)
- Grow files past ~500 lines without splitting
- Ship features without a headless test
