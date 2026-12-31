package epub

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func coverFixtureBytes(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 180, G: 30, B: 20, A: 255})
	img.Set(1, 0, color.RGBA{R: 20, G: 90, B: 180, A: 255})
	img.Set(0, 1, color.RGBA{R: 230, G: 210, B: 40, A: 255})
	img.Set(1, 1, color.RGBA{R: 30, G: 160, B: 70, A: 255})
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

func rebuiltCover(t *testing.T, raw []byte) ([]byte, string) {
	t.Helper()
	rebuilt := filepath.Join(t.TempDir(), "rebuilt.epub")
	if err := os.WriteFile(rebuilt, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	data, mime, err := Cover(rebuilt)
	if err != nil {
		t.Fatal(err)
	}
	return data, mime
}

func readZipEntry(t *testing.T, raw []byte, name string) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		handle, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = handle.Close() }()
		var buffer bytes.Buffer
		if _, err := buffer.ReadFrom(handle); err != nil {
			t.Fatal(err)
		}
		return buffer.String()
	}
	t.Fatalf("entrada %s ausente do epub", name)
	return ""
}

func TestRebuildWithCover_replacesExistingCoverAndKeepsTranslation(t *testing.T) {
	path := buildEPUB(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Teste</dc:title><dc:language>en</dc:language></metadata>
  <manifest>
    <item id="cover" href="images/cover.jpg" media-type="image/jpeg" properties="cover-image"/>
    <item id="ch01" href="ch01.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="ch01"/></spine>
</package>`,
		"OEBPS/images/cover.jpg": "\xff\xd8old-cover",
		"OEBPS/ch01.xhtml":       testChapter(),
	})
	custom := coverFixtureBytes(t, "jpeg")

	var out bytes.Buffer
	translations := map[string]string{"OEBPS/ch01.xhtml": `<p>Olá.</p>`}
	if err := RebuildWithCover(path, translations, "pt-BR", custom, "image/jpeg", &out); err != nil {
		t.Fatal(err)
	}

	data, mime := rebuiltCover(t, out.Bytes())
	if mime != "image/jpeg" || !bytes.Equal(data, custom) {
		t.Errorf("capa do epub = mime %q, bytes iguais=%v; queria a nova capa JPEG", mime, bytes.Equal(data, custom))
	}
	if body := readZipEntry(t, out.Bytes(), "OEBPS/ch01.xhtml"); !strings.Contains(body, "Olá.") {
		t.Errorf("capítulo sem tradução: %q", body)
	}
	if opf := readZipEntry(t, out.Bytes(), "OEBPS/content.opf"); !strings.Contains(opf, "pt-BR") {
		t.Errorf("idioma não atualizado: %q", opf)
	}
}

func TestRebuildWithCover_convertsNewCoverToExistingPNGFormat(t *testing.T) {
	path := buildEPUB(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Teste</dc:title></metadata>
  <manifest>
    <item id="cover" href="cover.png" media-type="image/png" properties="cover-image"/>
    <item id="ch01" href="ch01.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="ch01"/></spine>
</package>`,
		"OEBPS/cover.png":  "old-png",
		"OEBPS/ch01.xhtml": testChapter(),
	})
	customJPEG := coverFixtureBytes(t, "jpeg")

	var out bytes.Buffer
	if err := RebuildWithCover(path, nil, "", customJPEG, "image/jpeg", &out); err != nil {
		t.Fatal(err)
	}

	data, mime := rebuiltCover(t, out.Bytes())
	if mime != "image/png" {
		t.Fatalf("mime = %q, queria image/png (formato do slot existente)", mime)
	}
	if bytes.Equal(data, []byte("old-png")) || bytes.Equal(data, customJPEG) {
		t.Error("capa PNG do epub não foi convertida/substituída")
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || format != "png" {
		t.Errorf("bytes da capa não são um PNG válido: format=%q err=%v", format, err)
	}
}

func TestRebuildWithCover_addsCoverToEPUBWithoutCover(t *testing.T) {
	path := buildEPUB(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Sem Capa</dc:title><dc:language>en</dc:language></metadata>
  <manifest><item id="ch01" href="ch01.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="ch01"/></spine>
</package>`,
		"OEBPS/ch01.xhtml": testChapter(),
	})
	custom := coverFixtureBytes(t, "png")

	var out bytes.Buffer
	if err := RebuildWithCover(path, nil, "pt-BR", custom, "image/png", &out); err != nil {
		t.Fatal(err)
	}

	data, mime := rebuiltCover(t, out.Bytes())
	if mime != "image/png" || !bytes.Equal(data, custom) {
		t.Errorf("capa adicionada = mime %q, bytes iguais=%v", mime, bytes.Equal(data, custom))
	}
	opf := readZipEntry(t, out.Bytes(), "OEBPS/content.opf")
	for _, want := range []string{`properties="cover-image"`, `name="cover"`, `media-type="image/png"`} {
		if !strings.Contains(opf, want) {
			t.Errorf("OPF sem %q: %s", want, opf)
		}
	}
	if _, err := Parse(filepathFromBytes(t, out.Bytes())); err != nil {
		t.Errorf("epub com capa adicionada não faz parse: %v", err)
	}
}

func filepathFromBytes(t *testing.T, raw []byte) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "parse.epub")
	if err := os.WriteFile(target, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return target
}
