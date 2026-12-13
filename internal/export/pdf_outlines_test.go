package export

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type pdfObject struct {
	num  int
	body string
}

func buildTestPDF(objects []pdfObject, root int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int{}
	sort.Slice(objects, func(i, j int) bool { return objects[i].num < objects[j].num })
	maxNum := 0
	for _, obj := range objects {
		offsets[obj.num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", obj.num, obj.body)
		maxNum = max(maxNum, obj.num)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", maxNum+1)
	for num := 1; num <= maxNum; num++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxNum+1, root, xref)
	return buf.Bytes()
}

func testDocPDF() []byte {
	return buildTestPDF([]pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 /MediaBox [0 0 595 842] >>"},
		{3, "<< /Type /Page /Parent 2 0 R >>"},
		{4, "<< /Type /Page /Parent 2 0 R >>"},
	}, 1)
}

func appendIncremental(t *testing.T, base []byte, objects []pdfObject, root, size, prev int) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write(base)
	offsets := map[int]int{}
	for _, obj := range objects {
		offsets[obj.num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", obj.num, obj.body)
	}
	xref := buf.Len()
	buf.WriteString("xref\n")
	for _, obj := range objects {
		fmt.Fprintf(&buf, "%d 1\n%010d 00000 n \n", obj.num, offsets[obj.num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", size, root, prev, xref)
	return buf.Bytes()
}

func lastStartXrefBytes(t *testing.T, pdf []byte) int {
	t.Helper()
	idx := bytes.LastIndex(pdf, []byte("startxref"))
	if idx < 0 {
		t.Fatal("startxref missing")
	}
	fields := strings.Fields(string(pdf[idx+len("startxref"):]))
	if len(fields) == 0 {
		t.Fatal("startxref has no offset")
	}
	off, err := strconv.Atoi(fields[0])
	if err != nil {
		t.Fatal(err)
	}
	return off
}

func TestInjectPDFOutlinesAndOffsets(t *testing.T) {
	base := testDocPDF()
	items := []OutlineItem{
		{Level: 1, Title: "第一章", PageIndex: 0, TopPt: 800},
		{Level: 3, Title: "Section A", PageIndex: 1, TopPt: 600},
		{Level: 2, Title: "Second", PageIndex: 1, TopPt: 400},
	}
	out, err := InjectPDFOutlines(base, items)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, base) {
		t.Fatal("incremental update changed the original bytes")
	}
	for _, want := range []string{
		"/Outlines", "/Type /Outlines", "<FEFF7B2C4E007AE0>", "/Dest [3 0 R /XYZ 0 800 null]",
		"/Dest [4 0 R /XYZ 0 600 null]", "/Parent", "/First", "/Last", "/Count", "%%EOF",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("outline PDF lacks %q", want)
		}
	}
	xref := lastStartXrefBytes(t, out)
	if xref <= 0 || xref >= len(out) {
		t.Fatalf("startxref = %d", xref)
	}
	section := string(out[xref:])
	if !strings.HasPrefix(section, "xref\n") {
		t.Fatalf("startxref does not point at xref: %q", section[:min(20, len(section))])
	}
	lines := strings.Split(section, "\n")
	for i := 2; i+1 < len(lines); i++ {
		fields := strings.Fields(lines[i])
		if len(fields) != 3 || fields[2] != "n" {
			continue
		}
		off, err := strconv.Atoi(fields[0])
		if err != nil {
			t.Fatal(err)
		}
		header := string(out[off:min(off+20, len(out))])
		if !strings.Contains(header, "obj") {
			t.Fatalf("xref offset %d does not point at an object: %q", off, header)
		}
	}
}

func TestInjectPDFOutlinesIncrementalChainAndNestedPages(t *testing.T) {
	base := buildTestPDF([]pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R] /Count 3 /MediaBox [0 0 612 792] >>"},
		{3, "<< /Type /Pages /Parent 2 0 R /Kids [4 0 R 5 0 R] /Count 2 >>"},
		{4, "<< /Type /Page /Parent 3 0 R >>"},
		{5, "<< /Type /Page /Parent 3 0 R >>"},
	}, 1)
	baseXref := lastStartXrefBytes(t, base)
	updated := appendIncremental(t, base, []pdfObject{
		{2, "<< /Type /Pages /Kids [3 0 R 6 0 R] /Count 4 /MediaBox [0 0 612 792] >>"},
		{6, "<< /Type /Page /Parent 3 0 R /MediaBox [0 0 612 792] >>"},
	}, 1, 7, baseXref)
	out, err := InjectPDFOutlines(updated, []OutlineItem{
		{Level: 1, Title: "One", PageIndex: 0, TopPt: 700},
		{Level: 2, Title: "Last", PageIndex: 2, TopPt: 650},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "/Dest [6 0 R /XYZ 0 650 null]") {
		t.Fatalf("incremental page tree was not followed:\n%s", out[len(out)-1200:])
	}
}

func TestInjectPDFOutlinesGracefulFallbacks(t *testing.T) {
	base := testDocPDF()
	if got, err := InjectPDFOutlines(base, nil); err != nil || !bytes.Equal(got, base) {
		t.Fatal("empty items changed the PDF")
	}
	encrypted := bytes.Replace(base, []byte("/Size 5"), []byte("/Size 5 /Encrypt 9 0 R"), 1)
	if got, err := InjectPDFOutlines(encrypted, []OutlineItem{{Level: 1, Title: "x", PageIndex: 0}}); err != nil || !bytes.Equal(got, encrypted) {
		t.Fatal("encrypted PDF was changed")
	}
	stream := []byte("%PDF-1.5\n1 0 obj\n<< /Type /XRef /Size 2 /Root 2 0 R >>\nendobj\nstartxref\n9\n%%EOF\n")
	if got, err := InjectPDFOutlines(stream, []OutlineItem{{Level: 1, Title: "x", PageIndex: 0}}); err != nil || !bytes.Equal(got, stream) {
		t.Fatal("xref-stream PDF was changed")
	}
	if got, err := InjectPDFOutlines([]byte("not a pdf"), []OutlineItem{{Level: 1, Title: "x", PageIndex: 0}}); err != nil || string(got) != "not a pdf" {
		t.Fatal("malformed PDF was changed")
	}
}

func TestInjectPDFOutlinesClampsPageIndex(t *testing.T) {
	out, err := InjectPDFOutlines(testDocPDF(), []OutlineItem{
		{Level: 1, Title: "Low", PageIndex: -1, TopPt: 500},
		{Level: 1, Title: "High", PageIndex: 99, TopPt: 600},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	for _, want := range []string{"/Type /Outlines", "/Dest [3 0 R /XYZ 0 500 null]", "/Dest [4 0 R /XYZ 0 842 null]"} {
		if !strings.Contains(text, want) {
			t.Errorf("clamped bookmarks lack %q", want)
		}
	}
	if got := strings.Count(text, "/Title "); got != 2 {
		t.Errorf("bookmarks kept = %d, want 2", got)
	}
}

func TestInjectPDFOutlinesPreservesTrailerMetadata(t *testing.T) {
	base := bytes.Replace(testDocPDF(), []byte("/Root 1 0 R >>"), []byte("/Root 1 0 R /Info 9 0 R /ID [<0102> <0304>] >>"), 1)
	out, err := InjectPDFOutlines(base, []OutlineItem{{Level: 1, Title: "One", PageIndex: 0}})
	if err != nil {
		t.Fatal(err)
	}
	tail := string(out[len(base):])
	for _, want := range []string{"/Info 9 0 R", "/ID [<0102> <0304>]"} {
		if !strings.Contains(tail, want) {
			t.Errorf("incremental trailer lack %q", want)
		}
	}
}

func TestWithOutlinesSeparatesCatalogComment(t *testing.T) {
	got := withOutlines("<< /Type /Catalog /Pages 2 0 R % tail\n>>", 7)
	if !strings.Contains(got, "% tail \n/Outlines 7 0 R") {
		t.Fatalf("catalog comment can swallow /Outlines: %q", got)
	}
}
