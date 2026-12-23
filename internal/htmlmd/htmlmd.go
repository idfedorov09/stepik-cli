// Package htmlmd converts the HTML of Stepik step texts and comments into
// compact Markdown suitable for terminals and language models.
package htmlmd

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var blankLines = regexp.MustCompile(`\n{3,}`)

// Convert converts an HTML fragment to Markdown. Unparsable input is returned
// unchanged.
func Convert(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	root, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return src
	}
	c := &converter{}
	c.walk(root)

	out := strings.ReplaceAll(c.b.String(), "\u00a0", " ")
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	out = blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return strings.TrimSpace(out)
}

// converter renders an HTML tree into Markdown.
type converter struct {
	b strings.Builder
	// trailingNL counts the newlines at the end of b.
	trailingNL int
	lists      []*list
	inPre      bool
	// codeDepth is non-zero inside inline code, where emphasis is dropped.
	codeDepth int
}

type list struct {
	ordered bool
	n       int
}

func (c *converter) write(s string) {
	if s == "" {
		return
	}
	c.b.WriteString(s)
	trimmed := strings.TrimRight(s, "\n")
	if trimmed == "" {
		c.trailingNL += len(s)
	} else {
		c.trailingNL = len(s) - len(trimmed)
	}
}

// newlines ensures the output ends with at least n newlines.
func (c *converter) newlines(n int) {
	if c.b.Len() == 0 {
		return
	}
	for c.trailingNL < n {
		c.write("\n")
	}
}

// space writes a single separating space unless one is already present.
func (c *converter) space() {
	s := c.b.String()
	if len(s) > 0 && s[len(s)-1] != ' ' && s[len(s)-1] != '\n' {
		c.write(" ")
	}
}

func (c *converter) children(n *html.Node) {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c.walk(ch)
	}
}

func (c *converter) wrap(n *html.Node, marker string) {
	if c.codeDepth > 0 {
		c.children(n)
		return
	}
	c.write(marker)
	c.children(n)
	c.write(marker)
}

func (c *converter) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		c.text(n.Data)
		return
	case html.ElementNode:
		c.element(n)
	default:
		c.children(n)
	}
}

func (c *converter) text(data string) {
	if c.inPre {
		c.write(data)
		return
	}
	isSpace := func(b byte) bool { return b == ' ' || b == '\n' || b == '\t' || b == '\r' }
	t := strings.Join(strings.Fields(data), " ")
	if t == "" {
		if data != "" {
			c.space()
		}
		return
	}
	if isSpace(data[0]) {
		c.space()
	}
	c.write(t)
	if isSpace(data[len(data)-1]) {
		c.write(" ")
	}
}

func (c *converter) element(n *html.Node) {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head:
	case atom.Br:
		c.write("\n")
	case atom.P, atom.Div, atom.Section:
		c.newlines(2)
		c.children(n)
		c.newlines(2)
	case atom.Blockquote:
		c.newlines(2)
		c.write("> ")
		c.children(n)
		c.newlines(2)
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		c.newlines(2)
		c.write(strings.Repeat("#", int(n.Data[1]-'0')) + " ")
		c.children(n)
		c.newlines(2)
	case atom.Ul, atom.Ol:
		c.newlines(1)
		c.lists = append(c.lists, &list{ordered: n.DataAtom == atom.Ol})
		c.children(n)
		c.lists = c.lists[:len(c.lists)-1]
		c.newlines(1)
	case atom.Li:
		c.listItem(n)
	case atom.Pre:
		c.newlines(2)
		c.write("```\n")
		c.inPre = true
		c.children(n)
		c.inPre = false
		c.newlines(1)
		c.write("```")
		c.newlines(2)
	case atom.Code, atom.Tt, atom.Kbd:
		if c.inPre {
			c.children(n)
			return
		}
		c.codeDepth++
		c.write("`")
		c.children(n)
		c.write("`")
		c.codeDepth--
	case atom.Strong, atom.B:
		c.wrap(n, "**")
	case atom.Em, atom.I:
		c.wrap(n, "*")
	case atom.A:
		c.write("[")
		c.children(n)
		c.write("](" + attr(n, "href") + ")")
	case atom.Img:
		c.write("![" + attr(n, "alt") + "](" + attr(n, "src") + ")")
	case atom.Table, atom.Tbody, atom.Thead:
		c.newlines(1)
		c.children(n)
		c.newlines(1)
	case atom.Tr:
		c.tableRow(n)
	case atom.Video, atom.Iframe:
		if src := attr(n, "src"); src != "" {
			c.write("[media](" + src + ")")
		}
	default:
		c.children(n)
	}
}

func (c *converter) listItem(n *html.Node) {
	c.newlines(1)
	indent := ""
	if len(c.lists) > 1 {
		indent = strings.Repeat("  ", len(c.lists)-1)
	}
	if len(c.lists) > 0 && c.lists[len(c.lists)-1].ordered {
		l := c.lists[len(c.lists)-1]
		l.n++
		c.write(indent + strconv.Itoa(l.n) + ". ")
	} else {
		c.write(indent + "- ")
	}
	c.children(n)
	c.newlines(1)
}

func (c *converter) tableRow(n *html.Node) {
	c.newlines(1)
	first := true
	for cell := n.FirstChild; cell != nil; cell = cell.NextSibling {
		if cell.Type != html.ElementNode {
			continue
		}
		if !first {
			c.write(" | ")
		}
		first = false
		c.children(cell)
	}
	c.newlines(1)
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
