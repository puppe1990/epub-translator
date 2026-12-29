package export

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Block is one readable chunk of an EPUB XHTML body, ready for a PDF page.
type Block struct {
	Kind  string
	Level int
	Text  string
}

const (
	BlockHeading   = "heading"
	BlockParagraph = "paragraph"
	BlockListItem  = "list-item"
	BlockQuote     = "quote"
	BlockPre       = "pre"
)

var skipTags = map[string]bool{
	"script": true, "style": true, "svg": true, "img": true,
	"video": true, "audio": true, "iframe": true, "head": true,
}

// HTMLBlocks walks an XHTML body fragment into headings, paragraphs, lists
// and quotes. Images and other non-text media are dropped (v1 PDF).
func HTMLBlocks(fragment string) []Block {
	if strings.TrimSpace(fragment) == "" {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(fragment))
	if err != nil {
		text := collapseSpace(fragment)
		if text == "" {
			return nil
		}
		return []Block{{Kind: BlockParagraph, Text: text}}
	}
	return walkBlocks(doc)
}

func walkBlocks(node *html.Node) []Block {
	if node.Type == html.TextNode {
		text := collapseSpace(node.Data)
		if text == "" {
			return nil
		}
		return []Block{{Kind: BlockParagraph, Text: text}}
	}
	if node.Type != html.ElementNode {
		return childrenBlocks(node)
	}
	tag := strings.ToLower(node.Data)
	if skipTags[tag] {
		return nil
	}
	switch {
	case headingLevel(tag) > 0:
		return textBlock(node, BlockHeading, headingLevel(tag), false)
	case tag == "p":
		return textBlock(node, BlockParagraph, 0, false)
	case tag == "li":
		return textBlock(node, BlockListItem, 0, false)
	case tag == "blockquote":
		if hasBlockChild(node) {
			return childrenBlocks(node)
		}
		return textBlock(node, BlockQuote, 0, false)
	case tag == "pre":
		return textBlock(node, BlockPre, 0, true)
	default:
		return childrenBlocks(node)
	}
}

func textBlock(node *html.Node, kind string, level int, preserveSpace bool) []Block {
	text := collectText(node, preserveSpace)
	if text == "" {
		return nil
	}
	return []Block{{Kind: kind, Level: level, Text: text}}
}

func childrenBlocks(node *html.Node) []Block {
	var out []Block
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out = append(out, walkBlocks(child)...)
	}
	return out
}

func hasBlockChild(node *html.Node) bool {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		tag := strings.ToLower(child.Data)
		if tag == "p" || tag == "ul" || tag == "ol" || tag == "div" || headingLevel(tag) > 0 {
			return true
		}
	}
	return false
}

func headingLevel(tag string) int {
	if len(tag) != 2 || tag[0] != 'h' || tag[1] < '1' || tag[1] > '6' {
		return 0
	}
	return int(tag[1] - '0')
}

func collectText(node *html.Node, preserveSpace bool) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
			return
		}
		if n.Type != html.ElementNode {
			return
		}
		tag := strings.ToLower(n.Data)
		if skipTags[tag] {
			return
		}
		if tag == "br" {
			builder.WriteByte('\n')
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	if preserveSpace {
		return strings.TrimRightFunc(builder.String(), unicode.IsSpace)
	}
	return collapseSpace(builder.String())
}

func collapseSpace(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.Join(strings.Fields(line), " "))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
