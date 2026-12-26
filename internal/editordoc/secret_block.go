package editordoc

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// SecretBlockClass is the class of the editor's secret block, the span around
// whole lines only the game master reads.
const SecretBlockClass = "chronicle-secret-block"

// KeepSecretBlock puts a page's secret block back when its new text comes from
// somewhere that knows only secret words: Foundry and AI text send the block's
// lines back each marked on its own. Left like that the lines stay hidden, but
// the next one written under the "DM Notes" heading would not. stored is the
// page's text before the write. A run of lines with nothing open in them
// becomes one block again; nothing hidden is ever opened, and text with a
// block of its own, or for a page that had none, is returned as it came.
func KeepSecretBlock(stored, incoming string) string {
	if !strings.Contains(stored, SecretBlockClass) || strings.Contains(incoming, SecretBlockClass) {
		return incoming
	}
	body := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(incoming), body)
	if err != nil {
		return incoming
	}
	// run is hidden lines, tail the empty lines and rules after them: more
	// hidden lines take the tail in, anything else leaves its rules outside.
	var out, run, tail []*html.Node
	flush := func() {
		if len(run) > 0 {
			// Foundry's HTML leaves empty lines around the section it hid.
			for len(out) > 0 && lineSight(out[len(out)-1]) == sightEmpty {
				out = out[:len(out)-1]
			}
			out = append(out, secretBlock(run))
			for len(tail) > 0 && lineSight(tail[0]) == sightEmpty {
				tail = tail[1:]
			}
		}
		out = append(out, tail...)
		run, tail = nil, nil
	}
	folded := false
	for _, n := range nodes {
		switch lineSight(n) {
		case sightHidden:
			if len(run) == 0 {
				out, tail = append(out, tail...), nil
			}
			run, tail, folded = append(append(run, tail...), n), nil, true
		case sightEmpty, sightRule:
			tail = append(tail, n)
		default:
			flush()
			out = append(out, n)
		}
	}
	flush()
	if !folded {
		return incoming
	}
	var b strings.Builder
	for _, n := range out {
		if err := html.Render(&b, n); err != nil {
			return incoming
		}
	}
	return b.String()
}

// secretBlock wraps lines in one block. The marks inside go, since the block
// hides the lines whole. A heading that ends it gets an empty line, which is
// where its notes are written.
func secretBlock(lines []*html.Node) *html.Node {
	block := &html.Node{Type: html.ElementNode, DataAtom: atom.Span, Data: "span", Attr: []html.Attribute{
		{Key: "data-secret", Val: "true"}, {Key: "class", Val: SecretBlockClass},
	}}
	for _, n := range lines {
		block.AppendChild(n)
		dropSecretMarks(n)
	}
	if isHeading(block.LastChild) {
		block.AppendChild(&html.Node{Type: html.ElementNode, DataAtom: atom.P, Data: "p"})
	}
	return block
}

type sight int

const (
	sightEmpty  sight = iota // nothing to read
	sightRule                // a line across the page, nobody's secret
	sightHidden              // something to read, all of it a secret
	sightOpen                // something players read
)

// lineSight tells what players would read of one top-level node.
func lineSight(n *html.Node) sight {
	switch {
	case n.Type == html.TextNode:
		if strings.TrimSpace(n.Data) == "" {
			return sightEmpty
		}
		return sightOpen
	case n.Type != html.ElementNode:
		return sightEmpty
	case n.DataAtom == atom.Span && hasAttr(n, "data-secret"),
		n.DataAtom == atom.Figure && hasClass(n, "ce-img--gm"),
		hasClass(n, "ce-roll"):
		return sightHidden
	case n.DataAtom == atom.Hr:
		return sightRule
	case n.DataAtom == atom.Img:
		return sightOpen
	}
	worst := sightEmpty
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		worst = max(worst, lineSight(c))
	}
	return worst
}

// dropSecretMarks unwraps every secret span under n.
func dropSecretMarks(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.ElementNode {
			dropSecretMarks(c)
			if c.DataAtom == atom.Span && hasAttr(c, "data-secret") {
				for k := c.FirstChild; k != nil; k = c.FirstChild {
					c.RemoveChild(k)
					n.InsertBefore(k, c)
				}
				n.RemoveChild(c)
			}
		}
		c = next
	}
}

func isHeading(n *html.Node) bool {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return true
	}
	return false
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func hasClass(n *html.Node, class string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}
