// Package export renders Markdown as self-contained HTML and adds PDF bookmarks.
package export

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/KurobaRemu/Runa/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"
)

const PrintBackdropHex = "#ffffff"

type Options struct {
	Title, BaseDir                        string
	Theme                                 theme.Theme
	FontFamily, CodeFont                  string
	FontSize, LineHeight, MaxContentWidth float64
	InlineImages, PrintMode               bool
	MathSVG                               func(tex string, display bool) (string, error)
	MermaidSVG                            func(src string) (string, error)
}

type Heading struct {
	Level     int
	Title, ID string
}

type HTMLResult struct {
	HTML     string
	Headings []Heading
}

func RenderHTML(source string, opts Options) (HTMLResult, error) {
	doc := parser.New(parser.TyporaFull)
	doc.Set(source)
	headings, ids := collectHeadings(doc)
	w := &writer{doc: doc, opts: opts, headings: headings, headingIDs: ids, noteNums: map[string]int{}}
	w.root()
	return HTMLResult{HTML: w.b.String(), Headings: headings}, nil
}

func collectHeadings(doc *parser.Document) ([]Heading, map[int]string) {
	seen, byBlock := map[string]int{}, map[int]string{}
	var out []Heading
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind != parser.Heading { continue }
		title := strings.TrimSpace(parser.PlainText(doc.Inlines(i)))
		base := richtext.HeadingSlug(title)
		if base == "" { base = "section" }
		id := base
		if n := seen[base]; n > 0 { id = fmt.Sprintf("%s-%d", base, n) }
		seen[base]++
		out = append(out, Heading{Level: max(1, min(6, b.Level)), Title: title, ID: id})
		byBlock[i] = id
	}
	return out, byBlock
}

type writer struct {
	doc        *parser.Document
	opts       Options
	b          strings.Builder
	headings   []Heading
	headingIDs map[int]string
	notes      []string
	noteNums   map[string]int
}

func (w *writer) root() {
	o := w.options()
	w.b.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
	fmt.Fprintf(&w.b, "<title>%s</title><style>%s</style></head><body><article id=\"runa-export-root\">\n", html.EscapeString(o.Title), styles(o))
	w.blocks(0)
	w.footnotes()
	w.b.WriteString("</article></body></html>\n")
}

func (w *writer) options() Options {
	o := w.opts
	if !o.Theme.Palette.Canvas.IsSet() { o.Theme = theme.DefaultPair().Light }
	if o.Title == "" { o.Title = "Runa" }
	if o.FontSize <= 0 { o.FontSize = 16 }
	if o.LineHeight <= 0 { o.LineHeight = 1.7 }
	if o.MaxContentWidth <= 0 { o.MaxContentWidth = 720 }
	if o.FontFamily == "" { o.FontFamily = "-apple-system, BlinkMacSystemFont, 'SF Pro Text', sans-serif" }
	if o.CodeFont == "" { o.CodeFont = "'SF Mono', Menlo, monospace" }
	return o
}

func (w *writer) blocks(parent int) {
	var children []int
	for i := range w.doc.Children(parent) { children = append(children, i) }
	for k := 0; k < len(children); k++ {
		i := children[k]
		if w.doc.Block(i).Kind == parser.Heading {
			w.b.WriteString(`<div class="runa-keep-with-next">`)
			w.headingBlock(i)
			if k+1 < len(children) && w.doc.Block(children[k+1]).Kind != parser.Heading {
				w.block(children[k+1])
				k++
			}
			w.b.WriteString("</div>\n")
			continue
		}
		w.block(i)
	}
}

func (w *writer) headingBlock(i int) {
	level := max(1, min(6, w.doc.Block(i).Level))
	fmt.Fprintf(&w.b, "<h%d id=\"%s\">", level, html.EscapeString(w.headingIDs[i]))
	w.inlines(i)
	fmt.Fprintf(&w.b, "</h%d>\n", level)
}

func (w *writer) block(i int) {
	d, b := w.doc, w.doc.Block(i)
	switch b.Kind {
	case parser.Paragraph:
		if b.Start == b.End { return }
		if w.tight(i) {
			w.inlines(i)
			w.b.WriteByte('\n')
			return
		}
		w.b.WriteString("<p>")
		w.inlines(i)
		w.b.WriteString("</p>\n")
	case parser.Heading:
		w.headingBlock(i)
	case parser.ThematicBreak:
		w.b.WriteString("<hr>\n")
	case parser.CodeBlock:
		w.codeBlock(i)
	case parser.HTMLBlock:
		w.b.WriteString(sanitizeHTML(d.Lines(i)))
		w.b.WriteByte('\n')
	case parser.MathBlock:
		w.math(strings.TrimSpace(d.Lines(i)), true)
	case parser.TOC:
		w.toc()
	case parser.Quote:
		w.quote(i)
	case parser.List:
		tag, attrs := "ul", ""
		if b.Ordered {
			tag = "ol"
			if b.Number > 1 { attrs = fmt.Sprintf(" start=\"%d\"", b.Number) }
		}
		fmt.Fprintf(&w.b, "<%s%s>\n", tag, attrs)
		w.blocks(i)
		fmt.Fprintf(&w.b, "</%s>\n", tag)
	case parser.Item:
		w.b.WriteString("<li>")
		switch b.Task {
		case parser.Unchecked:
			w.b.WriteString(`<input type="checkbox" disabled> `)
		case parser.Checked:
			w.b.WriteString(`<input type="checkbox" checked disabled> `)
		}
		w.blocks(i)
		w.b.WriteString("</li>\n")
	case parser.Table:
		w.table(i)
	case parser.FootnoteDefinition, parser.FrontMatter:
	default:
		w.blocks(i)
	}
}

func (w *writer) tight(i int) bool {
	p := w.doc.Block(i).Parent
	if p <= 0 { return false }
	item := w.doc.Block(p)
	if item.Kind != parser.Item || item.Parent <= 0 { return false }
	list := w.doc.Block(item.Parent)
	return list.Kind == parser.List && list.Tight
}

func (w *writer) quote(i int) {
	b := w.doc.Block(i)
	if b.Alert != parser.NoAlert {
		name := strings.ToLower(b.Alert.String())
		fmt.Fprintf(&w.b, "<div class=\"markdown-alert markdown-alert-%s\">\n<p class=\"markdown-alert-title\">%s</p>\n", name, html.EscapeString(b.Alert.String()))
		w.blocks(i)
		w.b.WriteString("</div>\n")
		return
	}
	w.b.WriteString("<blockquote>\n")
	w.blocks(i)
	w.b.WriteString("</blockquote>\n")
}

func (w *writer) table(i int) {
	b := w.doc.Block(i)
	w.b.WriteString("<table>\n")
	body := false
	for r := range w.doc.Children(i) {
		row := w.doc.Block(r)
		if row.Header { w.b.WriteString("<thead>\n") } else if !body {
			w.b.WriteString("<tbody>\n")
			body = true
		}
		w.b.WriteString("<tr>\n")
		col := 0
		for c := range w.doc.Children(r) {
			tag, align := "td", ""
			if row.Header { tag = "th" }
			if col < len(b.Align) {
				switch b.Align[col] {
				case parser.AlignLeft:
					align = ` style="text-align:left"`
				case parser.AlignCenter:
					align = ` style="text-align:center"`
				case parser.AlignRight:
					align = ` style="text-align:right"`
				}
			}
			fmt.Fprintf(&w.b, "<%s%s>", tag, align)
			w.inlines(c)
			fmt.Fprintf(&w.b, "</%s>\n", tag)
			col++
		}
		w.b.WriteString("</tr>\n")
		if row.Header { w.b.WriteString("</thead>\n") }
	}
	if body { w.b.WriteString("</tbody>\n") }
	w.b.WriteString("</table>\n")
}

func (w *writer) codeBlock(i int) {
	b := w.doc.Block(i)
	lang, src := b.Language(), strings.TrimSuffix(w.doc.Lines(i), "\n")
	if strings.EqualFold(lang, "mermaid") && w.opts.MermaidSVG != nil {
		if svg, err := w.opts.MermaidSVG(src); err == nil && strings.TrimSpace(svg) != "" {
			w.b.WriteString(`<div class="mermaid-svg">`)
			w.b.WriteString(svg)
			w.b.WriteString("</div>\n")
			return
		}
	}
	w.b.WriteString("<pre><code")
	if lang != "" { fmt.Fprintf(&w.b, " class=\"language-%s\"", html.EscapeString(lang)) }
	w.b.WriteString(">")
	w.b.WriteString(html.EscapeString(src))
	w.b.WriteString("</code></pre>\n")
}

func (w *writer) math(tex string, display bool) {
	if w.opts.MathSVG != nil {
		if svg, err := w.opts.MathSVG(tex, display); err == nil && strings.TrimSpace(svg) != "" {
			class, tag := "math-inline", "span"
			if display { class, tag = "math-display", "div" }
			fmt.Fprintf(&w.b, "<%s class=\"math %s\">%s</%s>\n", tag, class, svg, tag)
			return
		}
	}
	if display {
		fmt.Fprintf(&w.b, "<div class=\"math math-display\">%s</div>\n", html.EscapeString(tex))
		return
	}
	fmt.Fprintf(&w.b, "<span class=\"math math-inline\">%s</span>", html.EscapeString(tex))
}

func (w *writer) toc() {
	w.b.WriteString("<nav class=\"runa-toc\" aria-label=\"Table of contents\"><ul>\n")
	for _, h := range w.headings { fmt.Fprintf(&w.b, "<li class=\"toc-level-%d\"><a href=\"#%s\">%s</a></li>\n", h.Level, html.EscapeString(h.ID), html.EscapeString(h.Title)) }
	w.b.WriteString("</ul></nav>\n")
}

func (w *writer) inlines(i int) { in := w.doc.Inlines(i); w.inline(in, 0, len(in)) }

func (w *writer) inline(in []parser.Inline, from, to int) {
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Text, parser.Mention, parser.Reference:
			w.b.WriteString(html.EscapeString(n.Text))
		case parser.SoftBreak:
			w.b.WriteByte('\n')
		case parser.LineBreak:
			w.b.WriteString("<br>\n")
		case parser.Code:
			fmt.Fprintf(&w.b, "<code>%s</code>", html.EscapeString(n.Text))
		case parser.Emphasis:
			w.b.WriteString("<em>")
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</em>")
		case parser.Strong:
			w.b.WriteString("<strong>")
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</strong>")
		case parser.Strikethrough:
			w.b.WriteString("<del>")
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</del>")
		case parser.Subscript:
			w.b.WriteString("<sub>")
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</sub>")
		case parser.Superscript:
			w.b.WriteString("<sup>")
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</sup>")
		case parser.Highlight:
			w.b.WriteString("<mark>")
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</mark>")
		case parser.Emoji:
			w.b.WriteString(html.EscapeString(n.Text))
		case parser.Link:
			fmt.Fprintf(&w.b, "<a href=\"%s\">", html.EscapeString(safeURL(n.Dest)))
			w.inline(in, k+1, n.Next)
			w.b.WriteString("</a>")
		case parser.Image:
			src, alt := w.image(n, in[k+1:n.Next])
			fmt.Fprintf(&w.b, "<img src=\"%s\" alt=\"%s\">", html.EscapeString(src), html.EscapeString(alt))
		case parser.HTML:
			w.b.WriteString(sanitizeHTML(n.Text))
		case parser.Math:
			w.math(n.Text, n.Display)
		case parser.FootnoteRef:
			w.footnoteRef(n.Text)
		}
	}
}

func (w *writer) image(n *parser.Inline, desc []parser.Inline) (string, string) {
	alt := parser.PlainText(desc)
	if !w.opts.InlineImages || n.Dest == "" { return safeURL(n.Dest), alt }
	if data, ok := w.embedImage(n.Dest); ok { return data, alt }
	return safeURL(n.Dest), alt
}

func (w *writer) embedImage(src string) (string, bool) {
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "" || strings.HasPrefix(src, "//") || strings.HasPrefix(src, "#") { return "", false }
	path := u.Path
	if path == "" || w.opts.BaseDir == "" { return "", false }
	if !filepath.IsAbs(path) { path = filepath.Join(w.opts.BaseDir, path) }
	realBase, err := filepath.EvalSymlinks(w.opts.BaseDir)
	if err != nil { return "", false }
	realPath, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil { return "", false }
	within, err := filepath.Rel(realBase, realPath)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) { return "", false }
	info, err := os.Stat(realPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 20<<20 { return "", false }
	data, err := os.ReadFile(realPath)
	if err != nil { return "", false }
	mime := imageMIME(realPath, data)
	if mime == "" { return "", false }
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), true
}

func imageMIME(path string, data []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".avif":
		return "image/avif"
	}
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		return "image/png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF8")):
		return "image/gif"
	case bytes.HasPrefix(data, []byte("RIFF")) && len(data) > 12 && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

func (w *writer) footnoteRef(label string) {
	if _, ok := w.noteNums[label]; !ok {
		w.noteNums[label] = len(w.notes) + 1
		w.notes = append(w.notes, label)
	}
	n := w.noteNums[label]
	fmt.Fprintf(&w.b, `<sup class="footnote-ref"><a href="#fn-%d" id="fnref-%d">%d</a></sup>`, n, n, n)
}

func (w *writer) footnotes() {
	if len(w.notes) == 0 { return }
	w.b.WriteString("<section class=\"footnotes\">\n<ol>\n")
	for i, label := range w.notes {
		fmt.Fprintf(&w.b, "<li id=\"fn-%d\">", i+1)
		if block, ok := w.doc.Footnote(label); ok { w.blocks(block) }
		fmt.Fprintf(&w.b, "<a class=\"footnote-backref\" href=\"#fnref-%d\">↩</a></li>\n", i+1)
	}
	w.b.WriteString("</ol>\n</section>\n")
}

func styles(o Options) string {
	p := o.Theme.Palette
	bg, text, muted, border, surface, accent := colorCSS(p.Canvas), colorCSS(p.Text), colorCSS(p.TextMuted), colorCSS(p.Border), colorCSS(p.Surface), colorCSS(p.Accent)
	mark, markText := colorCSS(p.Mark), colorCSS(p.MarkText)
	if o.PrintMode {
		bg, text, muted, border, surface, accent = PrintBackdropHex, "#1c1b19", "#585650", "#d9d4cb", "#f5f3ee", "#2d5da1"
		mark, markText = "#f3e5b0", "#2b2410"
	}
	font, code := safeCSSFont(o.FontFamily), safeCSSFont(o.CodeFont)
	root := fmt.Sprintf("max-width:%gpx;margin:0 auto;padding:56px 48px 72px", o.MaxContentWidth)
	if o.PrintMode { root = "max-width:none;margin:0 auto;padding:0" }
	return fmt.Sprintf(`:root{--canvas:%s;--text:%s;--muted:%s;--border:%s;--surface:%s;--accent:%s;--mark:%s;--mark-text:%s}
*{box-sizing:border-box}html{background:%s}body{margin:0;background:%s;color:var(--text);font-family:%s;font-size:%.2fpx;line-height:%.3f;-webkit-font-smoothing:antialiased}
#runa-export-root{%s;background:var(--canvas)}
h1,h2,h3,h4,h5,h6{line-height:1.25;margin:1.5em 0 .6em;font-weight:650;break-after:avoid;page-break-after:avoid}
h1{font-size:2em;border-bottom:1px solid var(--border);padding-bottom:.3em}h2{font-size:1.55em;border-bottom:1px solid var(--border);padding-bottom:.25em}
h3{font-size:1.28em}h4{font-size:1.1em}h5,h6{font-size:1em}p{margin:.75em 0}strong{font-weight:650}del{color:var(--muted)}
a{color:var(--accent);text-decoration:none}a:hover{text-decoration:underline}code,kbd,pre{font-family:%s}
code{font-size:.9em;background:var(--surface);border:1px solid var(--border);border-radius:4px;padding:.12em .3em}
pre{background:var(--surface);border:1px solid var(--border);border-radius:8px;padding:14px 16px;overflow:auto;line-height:1.55}
pre code{background:none;border:0;padding:0;font-size:.88em}blockquote{margin:1em 0;padding:.1em 1em;border-left:3px solid var(--border);color:var(--muted)}
mark{background:var(--mark);color:var(--mark-text);padding:0 .1em}img{max-width:100%%;height:auto;border-radius:6px}
table{border-collapse:collapse;width:100%%;margin:1em 0;font-size:.94em}th,td{border:1px solid var(--border);padding:7px 10px;vertical-align:top}
thead th{background:var(--surface);font-weight:650}ul,ol{padding-left:1.6em}li{margin:.25em 0}
input[type=checkbox]{margin:0 .35em 0 -1.2em;vertical-align:middle}
.markdown-alert{margin:1em 0;padding:2px 14px;border-left:4px solid var(--accent);background:var(--surface);border-radius:6px}
.markdown-alert-title{margin:.6em 0;font-weight:650;color:var(--accent)}
.markdown-alert-warning,.markdown-alert-caution{border-color:#b87626}.markdown-alert-warning .markdown-alert-title,.markdown-alert-caution .markdown-alert-title{color:#b87626}
.footnotes{margin-top:3em;border-top:1px solid var(--border);font-size:.9em;color:var(--muted)}
.footnote-ref a{padding:0 .1em}.footnote-backref{margin-left:.4em}
.runa-toc{margin:1em 0;padding:12px 18px;background:var(--surface);border:1px solid var(--border);border-radius:8px}
.runa-toc ul{list-style:none;padding:0;margin:0}.runa-toc li{margin:.25em 0}.toc-level-2{padding-left:1em}.toc-level-3{padding-left:2em}.toc-level-4,.toc-level-5,.toc-level-6{padding-left:3em}
.math{overflow-x:auto}.math-display{margin:1em 0;text-align:center}.math-inline{display:inline-block;vertical-align:middle}.mermaid-svg{text-align:center;margin:1em 0}
.runa-keep-with-next{break-inside: avoid; page-break-inside: avoid;}hr{border:0;border-top:1px solid var(--border);margin:2em 0}
@media print{:root{--canvas:#ffffff;--text:#1c1b19;--muted:#585650;--border:#d9d4cb;--surface:#f5f3ee;--accent:#2d5da1;--mark:#f3e5b0;--mark-text:#2b2410}html,body{background:%s!important;color:#1c1b19!important}#runa-export-root{max-width:none;padding:0;background:%s!important}a{color:#2d5da1}pre,table,blockquote,.math-display{break-inside:avoid;page-break-inside:avoid}}
@page{margin:0.4in}`, bg, text, muted, border, surface, accent, mark, markText, bg, bg, font, o.FontSize, o.LineHeight, root, code, PrintBackdropHex, PrintBackdropHex)
}

func safeCSSFont(s string) string { return strings.NewReplacer("</", "/", `"`, "", "<", "", ">", "", ";", "", "{", "", "}", "", "\r", "", "\n", "", "\x00", "").Replace(s) }

func colorCSS(c style.Color) string {
	if !c.IsSet() { return "transparent" }
	if c.A == 255 { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	return fmt.Sprintf("rgba(%d, %d, %d, %.3f)", c.R, c.G, c.B, float64(c.A)/255)
}

func safeURL(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" { return "" }
	var compact strings.Builder
	for i := 0; i < len(trimmed); i++ { if trimmed[i] > ' ' { compact.WriteByte(trimmed[i]) } }
	lower := strings.ToLower(compact.String())
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") { return "#" }
	if strings.HasPrefix(lower, "file:") { return "" }
	if strings.HasPrefix(lower, "data:") {
		for _, m := range []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/avif"} { if strings.HasPrefix(lower, "data:"+m+";base64,") { return trimmed } }
		return "#"
	}
	return trimmed
}

var allowedTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "blockquote": true, "br": true, "caption": true, "code": true, "col": true,
	"colgroup": true, "dd": true, "del": true, "details": true, "div": true, "dl": true, "dt": true, "em": true,
	"figcaption": true, "figure": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"hr": true, "i": true, "img": true, "input": true, "ins": true, "kbd": true, "li": true, "mark": true, "ol": true,
	"p": true, "pre": true, "s": true, "section": true, "small": true, "span": true, "strong": true, "sub": true,
	"summary": true, "sup": true, "table": true, "tbody": true, "td": true, "tfoot": true, "th": true, "thead": true,
	"tr": true, "u": true, "ul": true, "video": true, "audio": true, "source": true, "svg": true, "g": true,
	"path": true, "circle": true, "rect": true, "line": true, "polyline": true, "polygon": true, "text": true,
	"tspan": true, "defs": true, "lineargradient": true, "stop": true, "clippath": true, "use": true,
}

var dropContent = map[string]bool{"script": true, "style": true, "iframe": true, "object": true, "embed": true, "template": true, "noscript": true, "textarea": true, "form": true}

var allowedAttrs = map[string]bool{
	"href": true, "src": true, "alt": true, "title": true, "class": true, "id": true, "colspan": true, "rowspan": true,
	"align": true, "start": true, "checked": true, "disabled": true, "width": true, "height": true, "controls": true,
	"type": true, "value": true, "xmlns": true, "viewbox": true, "fill": true, "stroke": true, "d": true, "cx": true,
	"cy": true, "r": true, "x": true, "y": true, "x1": true, "x2": true, "y1": true, "y2": true, "transform": true,
	"points": true, "stroke-width": true, "stroke-linecap": true, "stroke-linejoin": true, "opacity": true,
	"fill-rule": true, "clip-rule": true, "clip-path": true, "offset": true, "stop-color": true, "gradientunits": true,
	"xlink:href": true, "duration": true, "lang": true,
}

func sanitizeHTML(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				out.WriteString(s[i:])
				break
			}
			out.WriteString(s[i : i+j])
			i += j
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			if j := strings.Index(s[i+4:], "-->"); j >= 0 { i += j + 7 } else { break }
			continue
		}
		j := strings.IndexByte(s[i:], '>')
		if j < 0 {
			out.WriteString(html.EscapeString(s[i:]))
			break
		}
		raw := s[i+1 : i+j]
		i += j + 1
		if raw == "" || strings.HasPrefix(raw, "!") || strings.HasPrefix(raw, "?") { continue }
		closing := strings.HasPrefix(raw, "/")
		if closing { raw = raw[1:] }
		raw = strings.TrimSpace(raw)
		nameEnd := strings.IndexAny(raw, " \t\r\n/")
		if nameEnd < 0 { nameEnd = len(raw) }
		name := strings.ToLower(raw[:nameEnd])
		if dropContent[name] {
			if !closing {
				lower := []byte(s[i:])
				for j, c := range lower { if 'A' <= c && c <= 'Z' { lower[j] = c + ('a' - 'A') } }
				if k := strings.Index(string(lower), "</"+name); k >= 0 {
					i += k
					if end := strings.IndexByte(s[i:], '>'); end >= 0 { i += end + 1 }
				}
			}
			continue
		}
		if !allowedTags[name] { continue }
		if closing {
			fmt.Fprintf(&out, "</%s>", name)
			continue
		}
		out.WriteByte('<')
		out.WriteString(raw[:nameEnd])
		out.WriteString(safeAttrs(raw[nameEnd:]))
		if strings.HasSuffix(raw, "/") { out.WriteString("/>") } else { out.WriteByte('>') }
	}
	return out.String()
}

func safeAttrs(s string) string {
	var out strings.Builder
	for len(s) > 0 {
		s = strings.TrimLeft(s, " \t\r\n/")
		if s == "" { break }
		end := strings.IndexAny(s, " \t\r\n=")
		if end < 0 { end = len(s) }
		key, value, hasValue := s[:end], "", false
		s = s[end:]
		if len(s) > 0 && s[0] == '=' {
			s, hasValue = s[1:], true
			if len(s) > 0 && (s[0] == '"' || s[0] == '\'') {
				quote := s[0]
				s = s[1:]
				if k := strings.IndexByte(s, quote); k >= 0 { value, s = s[:k], s[k+1:] } else { value, s = s, "" }
			} else if k := strings.IndexAny(s, " \t\r\n"); k >= 0 { value, s = s[:k], s[k:] } else { value, s = s, "" }
		}
		lower := strings.ToLower(key)
		if !allowedAttrs[lower] || strings.HasPrefix(lower, "on") { continue }
		if lower == "href" || lower == "src" || lower == "xlink:href" {
			lv := strings.ToLower(strings.TrimSpace(value))
			if strings.HasPrefix(lv, "javascript:") || strings.HasPrefix(lv, "vbscript:") { continue }
			value = safeURL(value)
		}
		if hasValue { fmt.Fprintf(&out, " %s=\"%s\"", key, html.EscapeString(value)) } else { fmt.Fprintf(&out, " %s", key) }
	}
	return out.String()
}

func WriteFileAtomic(path string, data []byte) error {
	if path == "" { return errors.New("export: empty output path") }
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil { return err }
	name := tmp.Name()
	defer func() {
		if tmp != nil {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil { return err }
	if err := tmp.Sync(); err != nil { return err }
	if err := tmp.Close(); err != nil { return err }
	tmp = nil
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
