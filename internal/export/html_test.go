package export

import (
	"reflect"
	"testing"
)

func TestHTMLBlocks_paragraphsAndHeadings(t *testing.T) {
	got := HTMLBlocks(`<h1>Título</h1><p>Olá <em>mundo</em>.</p>`)
	want := []Block{
		{Kind: BlockHeading, Level: 1, Text: "Título"},
		{Kind: BlockParagraph, Text: "Olá mundo."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestHTMLBlocks_listsQuotesAndBreaks(t *testing.T) {
	got := HTMLBlocks(`<ul><li>um</li><li>dois</li></ul><blockquote>Citação</blockquote><p>Linha<br/>quebra</p>`)
	want := []Block{
		{Kind: BlockListItem, Text: "um"},
		{Kind: BlockListItem, Text: "dois"},
		{Kind: BlockQuote, Text: "Citação"},
		{Kind: BlockParagraph, Text: "Linha\nquebra"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestHTMLBlocks_skipsImagesAndUnescapes(t *testing.T) {
	got := HTMLBlocks(`<p>Açaí &amp; café</p><img src="diag.png" alt="diagrama"/><p>Depois</p>`)
	want := []Block{
		{Kind: BlockParagraph, Text: "Açaí & café"},
		{Kind: BlockParagraph, Text: "Depois"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestHTMLBlocks_emptyFragment(t *testing.T) {
	if blocks := HTMLBlocks("  "); len(blocks) != 0 {
		t.Errorf("got %#v, want empty", blocks)
	}
}
