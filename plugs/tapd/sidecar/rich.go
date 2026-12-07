package main

import (
	htmlstd "html"
	"net/url"
	"strings"

	htmlnode "golang.org/x/net/html"
)

var richTags = map[string]bool{
	"a": true, "b": true, "blockquote": true, "br": true, "caption": true,
	"code": true, "col": true, "colgroup": true, "div": true, "em": true,
	"figcaption": true, "figure": true, "font": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "hr": true, "i": true,
	"img": true, "li": true, "ol": true, "p": true, "pre": true, "s": true,
	"source": true, "span": true, "strong": true, "table": true, "tbody": true,
	"td": true, "tfoot": true, "th": true, "thead": true, "tr": true, "u": true,
	"ul": true, "video": true,
}

var richAttrs = map[string]bool{
	"alt": true, "class": true, "colspan": true, "controls": true, "height": true,
	"href": true, "poster": true, "preload": true, "rowspan": true, "src": true,
	"style": true, "title": true, "type": true, "width": true,
}

var droppedTags = map[string]bool{
	"form": true, "iframe": true, "input": true, "math": true, "object": true,
	"script": true, "style": true, "svg": true,
}

func richURL(value string) bool {
	text := strings.TrimSpace(value)
	if text == "" {
		return false
	}
	if strings.HasPrefix(text, "//") {
		text = "https:" + text
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return scheme == "https" || scheme == "http"
}

func richStyle(value string) string {
	lower := strings.ToLower(value)
	for _, token := range []string{"url(", "expression(", "javascript:", "@import"} {
		if strings.Contains(lower, token) {
			return ""
		}
	}
	return value
}

// richText keeps a TAPD description's mixed images, video and tables while
// dropping executable markup: the page renders the result as HTML.
func richText(markup string) string {
	doc, err := htmlnode.Parse(strings.NewReader(markup))
	if err != nil {
		return ""
	}
	body := doc.FirstChild
	for body != nil && body.Type != htmlnode.ElementNode {
		body = body.NextSibling
	}
	if body != nil && strings.EqualFold(body.Data, "html") {
		for child := body.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == htmlnode.ElementNode && strings.EqualFold(child.Data, "body") {
				body = child
				break
			}
		}
	}
	if body == nil {
		return ""
	}
	var out strings.Builder
	var walk func(*htmlnode.Node)
	walk = func(n *htmlnode.Node) {
		if n.Type == htmlnode.TextNode {
			out.WriteString(htmlstd.EscapeString(n.Data))
			return
		}
		if n.Type != htmlnode.ElementNode {
			return
		}
		tag := strings.ToLower(n.Data)
		if droppedTags[tag] {
			return
		}
		if !richTags[tag] {
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
			return
		}
		out.WriteString("<" + tag)
		for _, attr := range n.Attr {
			key := strings.ToLower(attr.Key)
			if !richAttrs[key] {
				continue
			}
			value := attr.Val
			if key == "href" || key == "src" || key == "poster" {
				if !richURL(value) {
					continue
				}
			}
			if key == "style" {
				value = richStyle(value)
				if value == "" {
					continue
				}
			}
			out.WriteString(" " + key + `="` + htmlstd.EscapeString(value) + `"`)
		}
		out.WriteString(">")
		if tag == "img" || tag == "source" || tag == "col" || tag == "br" || tag == "hr" {
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
		out.WriteString("</" + tag + ">")
	}
	for child := body.FirstChild; child != nil; child = child.NextSibling {
		walk(child)
	}
	return out.String()
}
