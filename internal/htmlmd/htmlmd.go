// Package htmlmd превращает HTML условий/комментариев Stepik в компактный Markdown.
package htmlmd

import (
	"regexp"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var multiNL = regexp.MustCompile(`\n{3,}`)

type conv struct {
	b      strings.Builder
	lists  []*listState
	inPre  bool
	linkTo []string
}

type listState struct {
	ordered bool
	n       int
}

// Convert конвертирует фрагмент HTML в Markdown.
func Convert(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	root, err := xhtml.Parse(strings.NewReader(src))
	if err != nil {
		return src
	}
	c := &conv{}
	c.walk(root)
	out := strings.ReplaceAll(c.b.String(), "\u00a0", " ")
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	out = multiNL.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return strings.TrimSpace(out)
}

func (c *conv) nl(n int) {
	s := c.b.String()
	have := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\n'; i-- {
		have++
	}
	if len(s) == 0 {
		return
	}
	for ; have < n; have++ {
		c.b.WriteByte('\n')
	}
}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func (c *conv) children(n *xhtml.Node) {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c.walk(ch)
	}
}

func (c *conv) walk(n *xhtml.Node) {
	switch n.Type {
	case xhtml.TextNode:
		if c.inPre {
			c.b.WriteString(n.Data)
			return
		}
		t := strings.Join(strings.Fields(n.Data), " ")
		if t == "" {
			if strings.ContainsAny(n.Data, " \n\t") {
				s := c.b.String()
				if len(s) > 0 && s[len(s)-1] != ' ' && s[len(s)-1] != '\n' {
					c.b.WriteByte(' ')
				}
			}
			return
		}
		if len(n.Data) > 0 && strings.ContainsAny(n.Data[:1], " \n\t") {
			s := c.b.String()
			if len(s) > 0 && s[len(s)-1] != ' ' && s[len(s)-1] != '\n' {
				c.b.WriteByte(' ')
			}
		}
		c.b.WriteString(t)
		if strings.ContainsAny(n.Data[len(n.Data)-1:], " \n\t") {
			c.b.WriteByte(' ')
		}
		return
	case xhtml.ElementNode:
	default:
		c.children(n)
		return
	}

	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head:
		return
	case atom.Br:
		c.b.WriteString("\n")
	case atom.P, atom.Div, atom.Section, atom.Blockquote:
		c.nl(2)
		if n.DataAtom == atom.Blockquote {
			c.b.WriteString("> ")
		}
		c.children(n)
		c.nl(2)
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		lvl := int(n.Data[1] - '0')
		c.nl(2)
		c.b.WriteString(strings.Repeat("#", lvl) + " ")
		c.children(n)
		c.nl(2)
	case atom.Ul, atom.Ol:
		c.nl(1)
		c.lists = append(c.lists, &listState{ordered: n.DataAtom == atom.Ol})
		c.children(n)
		c.lists = c.lists[:len(c.lists)-1]
		c.nl(1)
	case atom.Li:
		c.nl(1)
		indent := ""
		if len(c.lists) > 1 {
			indent = strings.Repeat("  ", len(c.lists)-1)
		}
		if len(c.lists) > 0 && c.lists[len(c.lists)-1].ordered {
			l := c.lists[len(c.lists)-1]
			l.n++
			c.b.WriteString(indent + strconv.Itoa(l.n) + ". ")
		} else {
			c.b.WriteString(indent + "- ")
		}
		c.children(n)
		c.nl(1)
	case atom.Pre:
		c.nl(2)
		c.b.WriteString("```\n")
		c.inPre = true
		c.children(n)
		c.inPre = false
		c.nl(1)
		c.b.WriteString("```")
		c.nl(2)
	case atom.Code, atom.Tt, atom.Kbd:
		if c.inPre {
			c.children(n)
			return
		}
		c.b.WriteString("`")
		c.children(n)
		c.b.WriteString("`")
	case atom.Strong, atom.B:
		c.b.WriteString("**")
		c.children(n)
		c.b.WriteString("**")
	case atom.Em, atom.I:
		c.b.WriteString("*")
		c.children(n)
		c.b.WriteString("*")
	case atom.A:
		href := attr(n, "href")
		c.b.WriteString("[")
		c.children(n)
		c.b.WriteString("](" + href + ")")
	case atom.Img:
		c.b.WriteString("![" + attr(n, "alt") + "](" + attr(n, "src") + ")")
	case atom.Tr:
		c.nl(1)
		first := true
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type != xhtml.ElementNode {
				continue
			}
			if !first {
				c.b.WriteString(" | ")
			}
			first = false
			c.children(ch)
		}
		c.nl(1)
	case atom.Table, atom.Tbody, atom.Thead:
		c.nl(1)
		c.children(n)
		c.nl(1)
	case atom.Video, atom.Iframe:
		if s := attr(n, "src"); s != "" {
			c.b.WriteString("[media](" + s + ")")
		}
	default:
		c.children(n)
	}
}
