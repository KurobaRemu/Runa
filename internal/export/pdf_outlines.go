package export

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// OutlineItem is one PDF bookmark. PageIndex is zero-based and TopPt is the
// destination's y coordinate in PDF points; a non-positive TopPt falls back
// to the top of the page.
type OutlineItem struct {
	Level     int
	Title     string
	PageIndex int
	TopPt     float64
}

type pdfRef struct{ Num, Gen int }

type pdfVal struct {
	Kind  byte
	Num   float64
	Name  string
	Arr   []pdfVal
	Dict  map[string]pdfVal
	Ref   pdfRef
	Start int
	End   int
}

type pdfParser struct {
	b   []byte
	pos int
}

func (p *pdfParser) skip() {
	for p.pos < len(p.b) {
		switch p.b[p.pos] {
		case ' ', '\t', '\r', '\n', '\f', 0:
			p.pos++
		case '%':
			for p.pos < len(p.b) && p.b[p.pos] != '\n' { p.pos++ }
		default:
			return
		}
	}
}

func (p *pdfParser) word() string {
	p.skip()
	start := p.pos
	for p.pos < len(p.b) {
		c := p.b[p.pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' ||
			c == '(' || c == ')' || c == '<' || c == '>' || c == '[' || c == ']' ||
			c == '{' || c == '}' || c == '/' || c == '%' { break }
		p.pos++
	}
	return string(p.b[start:p.pos])
}

func (p *pdfParser) value() (pdfVal, bool) {
	p.skip()
	if p.pos >= len(p.b) { return pdfVal{}, false }
	start := p.pos
	switch p.b[p.pos] {
	case '<':
		if p.pos+1 < len(p.b) && p.b[p.pos+1] == '<' {
			p.pos += 2
			dict := map[string]pdfVal{}
			for {
				p.skip()
				if p.pos+1 < len(p.b) && p.b[p.pos] == '>' && p.b[p.pos+1] == '>' {
					p.pos += 2
					return pdfVal{Kind: 'd', Dict: dict, Start: start, End: p.pos}, true
				}
				if p.pos >= len(p.b) { return pdfVal{}, false }
				key, ok := p.value()
				if !ok || key.Kind != 'N' { return pdfVal{}, false }
				val, ok := p.value()
				if !ok { return pdfVal{}, false }
				dict[key.Name] = val
			}
		}
		end := bytes.IndexByte(p.b[p.pos+1:], '>')
		if end < 0 { return pdfVal{}, false }
		p.pos += end + 2
		return pdfVal{Kind: 's', Start: start, End: p.pos}, true
	case '[':
		p.pos++
		var arr []pdfVal
		for {
			p.skip()
			if p.pos >= len(p.b) { return pdfVal{}, false }
			if p.b[p.pos] == ']' {
				p.pos++
				return pdfVal{Kind: 'a', Arr: arr, Start: start, End: p.pos}, true
			}
			val, ok := p.value()
			if !ok { return pdfVal{}, false }
			arr = append(arr, val)
		}
	case '(':
		depth := 1
		p.pos++
		for p.pos < len(p.b) && depth > 0 {
			switch p.b[p.pos] {
			case '\\':
				p.pos += 2
			case '(':
				depth++
				p.pos++
			case ')':
				depth--
				p.pos++
			default:
				p.pos++
			}
		}
		if depth != 0 { return pdfVal{}, false }
		return pdfVal{Kind: 's', Start: start, End: p.pos}, true
	case '/':
		p.pos++
		nameStart := p.pos
		for p.pos < len(p.b) {
			c := p.b[p.pos]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' ||
				c == '(' || c == ')' || c == '<' || c == '>' || c == '[' || c == ']' ||
				c == '{' || c == '}' || c == '/' || c == '%' { break }
			p.pos++
		}
		return pdfVal{Kind: 'N', Name: string(p.b[nameStart:p.pos]), Start: start, End: p.pos}, true
	}
	tok := p.word()
	if tok == "" {
		p.pos++
		return pdfVal{Kind: 'b', Start: start, End: p.pos}, true
	}
	if n, err := strconv.ParseFloat(tok, 64); err == nil {
		save := p.pos
		second := p.word()
		if gen, err := strconv.Atoi(second); err == nil {
			mark := p.pos
			if p.word() == "R" { return pdfVal{Kind: 'r', Ref: pdfRef{Num: int(n), Gen: gen}, Start: start, End: p.pos}, true }
			p.pos = mark
		}
		p.pos = save
		return pdfVal{Kind: 'n', Num: n, Start: start, End: p.pos}, true
	}
	return pdfVal{Kind: 'b', Name: tok, Start: start, End: p.pos}, true
}

type xrefEntry struct {
	offset, gen int
	free        bool
}

func readXrefTable(pdf []byte, offset int) (map[int]xrefEntry, pdfVal, bool) {
	if offset < 0 || offset >= len(pdf) { return nil, pdfVal{}, false }
	p := &pdfParser{b: pdf, pos: offset}
	if p.word() != "xref" { return nil, pdfVal{}, false }
	entries := map[int]xrefEntry{}
	for {
		tok := p.word()
		if tok == "trailer" {
			trailer, ok := p.value()
			if !ok || trailer.Kind != 'd' { return nil, pdfVal{}, false }
			return entries, trailer, true
		}
		if tok == "" { return nil, pdfVal{}, false }
		start, err := strconv.Atoi(tok)
		if err != nil { return nil, pdfVal{}, false }
		count, err := strconv.Atoi(p.word())
		if err != nil || count < 0 { return nil, pdfVal{}, false }
		for i := 0; i < count; i++ {
			off, err := strconv.Atoi(p.word())
			if err != nil { return nil, pdfVal{}, false }
			gen, err := strconv.Atoi(p.word())
			if err != nil { return nil, pdfVal{}, false }
			typ := p.word()
			switch typ {
			case "n":
				entries[start+i] = xrefEntry{offset: off, gen: gen}
			case "f":
				entries[start+i] = xrefEntry{offset: off, gen: gen, free: true}
			default:
				return nil, pdfVal{}, false
			}
		}
	}
}

func lastStartXref(pdf []byte) (int, bool) {
	idx := bytes.LastIndex(pdf, []byte("startxref"))
	if idx < 0 { return 0, false }
	p := &pdfParser{b: pdf, pos: idx + len("startxref")}
	off, err := strconv.Atoi(p.word())
	if err != nil || off < 0 || off >= len(pdf) { return 0, false }
	return off, true
}

func objectAt(pdf []byte, offset int) (pdfVal, pdfRef, bool) {
	if offset < 0 || offset >= len(pdf) { return pdfVal{}, pdfRef{}, false }
	p := &pdfParser{b: pdf, pos: offset}
	num, err := strconv.Atoi(p.word())
	if err != nil { return pdfVal{}, pdfRef{}, false }
	gen, err := strconv.Atoi(p.word())
	if err != nil { return pdfVal{}, pdfRef{}, false }
	if p.word() != "obj" { return pdfVal{}, pdfRef{}, false }
	val, ok := p.value()
	if !ok { return pdfVal{}, pdfRef{}, false }
	return val, pdfRef{Num: num, Gen: gen}, true
}

type pdfDoc struct {
	pdf       []byte
	entries   map[int]xrefEntry
	root      pdfRef
	size      int
	catalog   pdfVal
	catalogID pdfRef
	pages     []int
	heights   map[int]float64
	next      int
	cache     map[int]pdfVal
	info, id  string
}

func parsePDF(pdf []byte) (*pdfDoc, bool) {
	last, ok := lastStartXref(pdf)
	if !ok { return nil, false }
	d := &pdfDoc{pdf: pdf, entries: map[int]xrefEntry{}, heights: map[int]float64{}, cache: map[int]pdfVal{}}
	cur, haveRoot := last, false
	seen := map[int]bool{}
	for cur >= 0 {
		if seen[cur] { return nil, false }
		seen[cur] = true
		entries, trailer, ok := readXrefTable(pdf, cur)
		if !ok || trailer.Dict == nil { return nil, false }
		if _, ok := trailer.Dict["Encrypt"]; ok { return nil, false }
		if _, ok := trailer.Dict["XRefStm"]; ok { return nil, false }
		if !haveRoot {
			if ref, ok := refValue(trailer.Dict["Root"]); ok { d.root, haveRoot = ref, true }
			if v, ok := trailer.Dict["Info"]; ok { d.info = string(pdf[v.Start:v.End]) }
			if v, ok := trailer.Dict["ID"]; ok { d.id = string(pdf[v.Start:v.End]) }
		}
		if n, ok := numValue(trailer.Dict["Size"]); ok && int(n) > d.size { d.size = int(n) }
		for num, entry := range entries { if _, exists := d.entries[num]; !exists { d.entries[num] = entry } }
		prev := -1
		if n, ok := numValue(trailer.Dict["Prev"]); ok { prev = int(n) }
		cur = prev
	}
	if !haveRoot { return nil, false }
	entry, ok := d.entries[d.root.Num]
	if !ok || entry.free { return nil, false }
	catalog, ref, ok := objectAt(pdf, entry.offset)
	if !ok || catalog.Kind != 'd' || ref.Num != d.root.Num { return nil, false }
	d.catalog, d.catalogID = catalog, ref
	pagesVal, ok := catalog.Dict["Pages"]
	if !ok { return nil, false }
	if !d.collectPages(pagesVal, 0, 792, map[int]bool{}) { return nil, false }
	maxObj := d.root.Num
	for num := range d.entries { if num > maxObj { maxObj = num } }
	if d.size <= maxObj { d.size = maxObj + 1 }
	d.next = d.size
	return d, len(d.pages) > 0
}

func (d *pdfDoc) object(num int) (pdfVal, bool) {
	if v, ok := d.cache[num]; ok { return v, v.Kind != 0 }
	entry, ok := d.entries[num]
	if !ok || entry.free {
		d.cache[num] = pdfVal{}
		return pdfVal{}, false
	}
	val, ref, ok := objectAt(d.pdf, entry.offset)
	if !ok || ref.Num != num {
		d.cache[num] = pdfVal{}
		return pdfVal{}, false
	}
	d.cache[num] = val
	return val, true
}

func (d *pdfDoc) collectPages(v pdfVal, num int, inherited float64, seen map[int]bool) bool {
	if v.Kind == 'r' {
		num = v.Ref.Num
		if seen[num] { return true }
		seen[num] = true
		obj, ok := d.object(num)
		if !ok { return false }
		v = obj
	}
	if v.Kind != 'd' { return false }
	if h := mediaHeight(v.Dict["MediaBox"]); h > 0 { inherited = h }
	typ := ""
	if t, ok := v.Dict["Type"]; ok { typ = t.Name }
	if kids, ok := v.Dict["Kids"]; ok {
		if kids.Kind != 'a' { return false }
		for _, kid := range kids.Arr { if kid.Kind == 'r' { if !d.collectPages(kid, kid.Ref.Num, inherited, seen) { return false } } }
		return true
	}
	if typ != "" && typ != "Page" { return false }
	if num > 0 {
		d.pages = append(d.pages, num)
		d.heights[num] = inherited
	}
	return true
}

func mediaHeight(v pdfVal) float64 {
	if v.Kind != 'a' || len(v.Arr) < 4 { return 0 }
	for i := 0; i < 4; i++ { if v.Arr[i].Kind != 'n' { return 0 } }
	h := v.Arr[3].Num - v.Arr[1].Num
	if h > 0 { return h }
	return 0
}

func numValue(v pdfVal) (float64, bool) { return v.Num, v.Kind == 'n' }

func refValue(v pdfVal) (pdfRef, bool) { return v.Ref, v.Kind == 'r' }

type outlineNode struct {
	item     OutlineItem
	pageNum  int
	num      int
	parent   *outlineNode
	children []*outlineNode
	prev     *outlineNode
	next     *outlineNode
}

func buildOutline(d *pdfDoc, items []OutlineItem) ([]*outlineNode, []*outlineNode) {
	var roots []*outlineNode
	var stack []*outlineNode
	var all []*outlineNode
	for _, item := range items {
		if item.PageIndex >= len(d.pages) { item.PageIndex, item.TopPt = len(d.pages)-1, 0 } else if item.PageIndex < 0 { item.PageIndex = 0 }
		level := max(1, min(6, item.Level))
		item.Level = level
		node := &outlineNode{item: item, pageNum: d.pages[item.PageIndex]}
		for len(stack) > 0 && stack[len(stack)-1].item.Level >= level { stack = stack[:len(stack)-1] }
		if len(stack) == 0 { roots = append(roots, node) } else {
			parent := stack[len(stack)-1]
			node.parent = parent
			parent.children = append(parent.children, node)
		}
		stack, all = append(stack, node), append(all, node)
	}
	for _, parent := range all { for i, child := range parent.children { if i > 0 { child.prev, parent.children[i-1].next = parent.children[i-1], child } } }
	for i, root := range roots { if i > 0 { root.prev, roots[i-1].next = roots[i-1], root } }
	return roots, all
}

func subtreeCount(n *outlineNode) int {
	count := len(n.children)
	for _, child := range n.children { count += subtreeCount(child) }
	return count
}

var outlineKeyRE = regexp.MustCompile(`(?s)/Outlines\s+\d+\s+\d+\s+R\s*`)

func withOutlines(raw string, id int) string {
	raw = strings.TrimSpace(outlineKeyRE.ReplaceAllString(raw, ""))
	key := fmt.Sprintf("\n/Outlines %d 0 R ", id)
	if idx := strings.LastIndex(raw, ">>"); idx >= 0 { return strings.TrimSpace(raw[:idx]) + " " + key + strings.TrimSpace(raw[idx:]) }
	if raw == "" { return "<< " + key + ">>" }
	return "<< " + key + raw + " >>"
}

// InjectPDFOutlines appends a standard incremental update with an /Outlines
// tree. It returns the input unchanged for unsupported or malformed PDFs.
func InjectPDFOutlines(pdf []byte, items []OutlineItem) ([]byte, error) {
	if len(items) == 0 || len(pdf) == 0 { return pdf, nil }
	d, ok := parsePDF(pdf)
	if !ok { return pdf, nil }
	roots, all := buildOutline(d, items)
	if len(roots) == 0 { return pdf, nil }
	next := d.next
	outlineNum := next
	next++
	for _, node := range all {
		node.num = next
		next++
	}
	var buf bytes.Buffer
	base := len(pdf)
	if base > 0 && pdf[base-1] != '\n' { buf.WriteByte('\n') }
	offsets, gens := map[int]int{}, map[int]int{}
	writeObject := func(num, gen int, body string) {
		offsets[num], gens[num] = base+buf.Len(), gen
		fmt.Fprintf(&buf, "%d %d obj\n%s\nendobj\n", num, gen, body)
	}
	catalogRaw := string(pdf[d.catalog.Start:d.catalog.End])
	writeObject(d.catalogID.Num, d.catalogID.Gen, withOutlines(catalogRaw, outlineNum))
	rootBody := fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count %d >>", roots[0].num, roots[len(roots)-1].num, len(all))
	writeObject(outlineNum, 0, rootBody)
	for _, node := range all {
		parent := outlineNum
		if node.parent != nil { parent = node.parent.num }
		height := d.heights[node.pageNum]
		if height <= 0 { height = 792 }
		top := node.item.TopPt
		if top <= 0 || top > height { top = height }
		parts := []string{
			"/Title " + pdfTitle(node.item.Title),
			fmt.Sprintf("/Parent %d 0 R", parent),
			fmt.Sprintf("/Dest [%d 0 R /XYZ 0 %s null]", node.pageNum, formatPDFNumber(top)),
		}
		if len(node.children) > 0 { parts = append(parts, fmt.Sprintf("/First %d 0 R /Last %d 0 R /Count %d", node.children[0].num, node.children[len(node.children)-1].num, subtreeCount(node))) }
		if node.prev != nil { parts = append(parts, fmt.Sprintf("/Prev %d 0 R", node.prev.num)) }
		if node.next != nil { parts = append(parts, fmt.Sprintf("/Next %d 0 R", node.next.num)) }
		writeObject(node.num, 0, "<< "+strings.Join(parts, " ")+" >>")
	}
	xrefOffset := base + buf.Len()
	buf.WriteString("xref\n")
	nums := make([]int, 0, len(offsets))
	for num := range offsets { nums = append(nums, num) }
	sort.Ints(nums)
	for i := 0; i < len(nums); {
		j := i + 1
		for j < len(nums) && nums[j] == nums[j-1]+1 { j++ }
		fmt.Fprintf(&buf, "%d %d\n", nums[i], j-i)
		for _, num := range nums[i:j] { fmt.Fprintf(&buf, "%010d %05d n \n", offsets[num], gens[num]) }
		i = j
	}
	meta := ""
	if d.info != "" { meta += " /Info " + d.info }
	if d.id != "" { meta += " /ID " + d.id }
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d %d R%s /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", next, d.catalogID.Num, d.catalogID.Gen, meta, d.lastXref(), xrefOffset)
	out := make([]byte, 0, len(pdf)+buf.Len())
	out = append(out, pdf...)
	out = append(out, buf.Bytes()...)
	return out, nil
}

func (d *pdfDoc) lastXref() int {
	last, _ := lastStartXref(d.pdf)
	return last
}

func formatPDFNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func pdfTitle(s string) string {
	units := utf16.Encode([]rune(s))
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, unit := range units { fmt.Fprintf(&b, "%04X", unit) }
	b.WriteByte('>')
	return b.String()
}
