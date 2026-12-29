package export

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"

	"github.com/puppe1990/epub-translator/internal/models"
)

// PDFChapterBody prefers the finished translation and falls back to the
// original XHTML, matching EPUB rebuild.
func PDFChapterBody(ch models.Chapter) string {
	if ch.Status == "done" && strings.TrimSpace(ch.TranslatedText) != "" {
		return ch.TranslatedText
	}
	return ch.SourceText
}

// PDF renders a printable A4 of the book: optional cover, then one chapter
// per page start. In-chapter images stay out of v1.
func PDF(book models.Book, chapters []models.Chapter, cover []byte, coverMIME string) ([]byte, error) {
	regular, err := fontFS.ReadFile("fonts/SourceSerif4-Regular.ttf")
	if err != nil {
		return nil, fmt.Errorf("embed regular font: %w", err)
	}
	bold, err := fontFS.ReadFile("fonts/SourceSerif4-Bold.ttf")
	if err != nil {
		return nil, fmt.Errorf("embed bold font: %w", err)
	}
	italic, err := fontFS.ReadFile("fonts/SourceSerif4-Italic.ttf")
	if err != nil {
		return nil, fmt.Errorf("embed italic font: %w", err)
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle(book.Title, true)
	pdf.SetAuthor(book.Author, true)
	pdf.SetLang("pt-BR")
	pdf.AddUTF8FontFromBytes("serif", "", regular)
	pdf.AddUTF8FontFromBytes("serif", "B", bold)
	pdf.AddUTF8FontFromBytes("serif", "I", italic)
	pdf.SetMargins(18, 20, 18)
	pdf.SetAutoPageBreak(true, 18)

	writeCover(pdf, cover, coverMIME)
	if len(chapters) == 0 && pdf.PageNo() == 0 {
		pdf.AddPage()
		pdf.SetFont("serif", "B", 18)
		pdf.MultiCell(0, 10, book.Title, "", "L", false)
	}
	for _, chapter := range chapters {
		writeChapter(pdf, chapter)
	}
	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("pdf: %w", err)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("pdf output: %w", err)
	}
	return buf.Bytes(), nil
}

func writeCover(pdf *fpdf.Fpdf, cover []byte, mime string) {
	kind := fpdfImageType(mime)
	if kind == "" || len(cover) == 0 {
		return
	}
	pdf.AddPage()
	opt := fpdf.ImageOptions{ImageType: kind}
	info := pdf.RegisterImageOptionsReader("cover", opt, bytes.NewReader(cover))
	if info == nil {
		return
	}
	pageW, pageH := pdf.GetPageSize()
	imgW, imgH := info.Extent()
	if imgW == 0 || imgH == 0 {
		return
	}
	scale := pageW / imgW
	if imgH*scale > pageH {
		scale = pageH / imgH
	}
	width, height := imgW*scale, imgH*scale
	x := (pageW - width) / 2
	y := (pageH - height) / 2
	pdf.ImageOptions("cover", x, y, width, height, false, opt, 0, "")
}

func writeChapter(pdf *fpdf.Fpdf, chapter models.Chapter) {
	pdf.AddPage()
	pdf.SetTextColor(40, 40, 40)
	pdf.SetFont("serif", "", 10)
	pdf.CellFormat(0, 6, fmt.Sprintf("Capítulo %d", chapter.Position), "", 1, "L", false, 0, "")
	pdf.SetFont("serif", "B", 16)
	pdf.MultiCell(0, 8, chapter.Title, "", "L", false)
	pdf.Ln(4)
	for _, block := range HTMLBlocks(PDFChapterBody(chapter)) {
		writeBlock(pdf, block)
	}
}

func writeBlock(pdf *fpdf.Fpdf, block Block) {
	switch block.Kind {
	case BlockHeading:
		size := headingSize(block.Level)
		pdf.Ln(2)
		pdf.SetFont("serif", "B", size)
		pdf.MultiCell(0, size*0.55, block.Text, "", "L", false)
		pdf.Ln(2)
	case BlockQuote:
		pdf.SetFont("serif", "I", 11)
		pdf.MultiCell(0, 6, block.Text, "", "L", false)
		pdf.Ln(2)
	case BlockListItem:
		pdf.SetFont("serif", "", 11)
		pdf.MultiCell(0, 6, "• "+block.Text, "", "L", false)
		pdf.Ln(1)
	case BlockPre:
		pdf.SetFont("serif", "", 9)
		pdf.MultiCell(0, 5, block.Text, "", "L", false)
		pdf.Ln(2)
	default:
		pdf.SetFont("serif", "", 11)
		pdf.MultiCell(0, 6, block.Text, "", "L", false)
		pdf.Ln(2)
	}
}

func headingSize(level int) float64 {
	switch {
	case level <= 1:
		return 16
	case level == 2:
		return 14
	default:
		return 12
	}
}

func fpdfImageType(mime string) string {
	switch strings.ToLower(mime) {
	case "image/png":
		return "PNG"
	case "image/jpeg", "image/jpg":
		return "JPG"
	default:
		return ""
	}
}
