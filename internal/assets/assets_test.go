package assets

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/settings"
)

var assetName = regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{8}(?:-\d+)?\.(?:png|jpg|gif|webp|svg)$`)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(20 + x*30), G: uint8(40 + y*40), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSaveBytesStrategies(t *testing.T) {
	now := time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		strategy settings.ImageAssetPolicy
		wantDir  string
		wantLink string
	}{
		{name: "assets", strategy: settings.ImageAssets, wantDir: "assets", wantLink: "assets/"},
		{name: "document assets", strategy: settings.ImageDocAssets, wantDir: "note.assets", wantLink: "note.assets/"},
		{name: "path only paste", strategy: settings.ImageKeepOriginal, wantDir: "assets", wantLink: "assets/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			docDir := t.TempDir()
			doc := filepath.Join(docDir, "note.md")
			stateDir := t.TempDir()
			data := testPNG(t, 4, 3)
			result, err := SaveBytes(doc, "", stateDir, tc.strategy, data, ".png", now)
			if err != nil {
				t.Fatal(err)
			}
			if got := filepath.Base(filepath.Dir(result.Path)); got != tc.wantDir {
				t.Fatalf("asset folder = %q, want %q", got, tc.wantDir)
			}
			if !assetName.MatchString(filepath.Base(result.Path)) {
				t.Fatalf("asset name = %q", filepath.Base(result.Path))
			}
			if !strings.HasPrefix(result.MarkdownPath, tc.wantLink) {
				t.Fatalf("Markdown path = %q, want prefix %q", result.MarkdownPath, tc.wantLink)
			}
			written, err := os.ReadFile(result.Path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(written, data) {
				t.Fatal("saved bytes differ from the picture")
			}
		})
	}
}

func TestSaveFilePathOnlyKeepsOriginal(t *testing.T) {
	docDir := t.TempDir()
	doc := filepath.Join(docDir, "note.md")
	stateDir := t.TempDir()
	inside := filepath.Join(docDir, "my picture.png")
	data := testPNG(t, 2, 2)
	if err := os.WriteFile(inside, data, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := SaveFile(doc, "", stateDir, settings.ImageKeepOriginal, inside, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if result.Path != inside || result.MarkdownPath != "my%20picture.png" {
		t.Fatalf("inside path-only = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(docDir, "assets")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("path-only created an asset folder: %v", err)
	}

	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "shot.png")
	if err := os.WriteFile(outside, data, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err = SaveFile(doc, "", stateDir, settings.ImageKeepOriginal, outside, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := url.PathUnescape(result.MarkdownPath)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(filepath.FromSlash(decoded)) {
		t.Fatalf("outside path-only link = %q, want an absolute path", result.MarkdownPath)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("path-only moved the original: %v", err)
	}
}

func TestSaveFileCopiesAndNamesCollisions(t *testing.T) {
	docDir := t.TempDir()
	doc := filepath.Join(docDir, "note.md")
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "photo.png")
	data := testPNG(t, 3, 3)
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	first, err := SaveFile(doc, "", t.TempDir(), settings.ImageAssets, src, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SaveFile(doc, "", t.TempDir(), settings.ImageAssets, src, now)
	if err != nil {
		t.Fatal(err)
	}
	third, err := SaveFile(doc, "", t.TempDir(), settings.ImageAssets, src, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Path == second.Path || second.Path == third.Path || first.Path == third.Path {
		t.Fatalf("collisions reused a path: %q %q %q", first.Path, second.Path, third.Path)
	}
	for _, result := range []SaveResult{first, second, third} {
		if !assetName.MatchString(filepath.Base(result.Path)) {
			t.Fatalf("asset name = %q", filepath.Base(result.Path))
		}
		written, err := os.ReadFile(result.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(written, data) {
			t.Fatal("collision copy changed the picture")
		}
	}
	if !strings.HasSuffix(second.Path, "-2.png") || !strings.HasSuffix(third.Path, "-3.png") {
		t.Fatalf("collision names = %q, %q", filepath.Base(second.Path), filepath.Base(third.Path))
	}
}

func TestJPEGEXIFOrientationSixRotatesPixels(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	red := color.RGBA{R: 240, G: 20, B: 20, A: 255}
	green := color.RGBA{R: 20, G: 230, B: 40, A: 255}
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			if x < 20 {
				img.Set(x, y, red)
			} else {
				img.Set(x, y, green)
			}
		}
	}
	data := withEXIFOrientation(t, img, 6)
	if got := jpegOrientation(data); got != 6 {
		t.Fatalf("test JPEG orientation = %d, want 6", got)
	}
	doc := filepath.Join(t.TempDir(), "note.md")
	result, err := SaveBytes(doc, "", t.TempDir(), settings.ImageAssets, data, ".jpg", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(result.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got := jpegOrientation(written); got != 1 {
		t.Fatalf("normalized JPEG still reports orientation %d", got)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(written))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 20 || config.Height != 40 {
		t.Fatalf("normalized size = %dx%d, want 20x40", config.Width, config.Height)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(written))
	if err != nil {
		t.Fatal(err)
	}
	if !similarColor(decoded.At(10, 10), red) {
		t.Fatalf("top half pixel = %v, want the rotated red half", decoded.At(10, 10))
	}
	if !similarColor(decoded.At(10, 30), green) {
		t.Fatalf("bottom half pixel = %v, want the rotated green half", decoded.At(10, 30))
	}
}

func TestOrientImageEXIFOrientations(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 3))
	red := color.RGBA{R: 240, G: 20, B: 20, A: 255}
	green := color.RGBA{R: 20, G: 230, B: 40, A: 255}
	blue := color.RGBA{R: 30, G: 50, B: 240, A: 255}
	source.Set(0, 0, red)
	source.Set(1, 0, green)
	source.Set(0, 2, blue)

	for _, tc := range []struct {
		orientation int
		width       int
		height      int
		corners     map[image.Point]image.Point
	}{
		{2, 2, 3, map[image.Point]image.Point{{0, 0}: {1, 0}, {1, 0}: {0, 0}, {0, 2}: {1, 2}}},
		{3, 2, 3, map[image.Point]image.Point{{0, 0}: {1, 2}, {1, 0}: {0, 2}, {0, 2}: {1, 0}}},
		{4, 2, 3, map[image.Point]image.Point{{0, 0}: {0, 2}, {1, 0}: {1, 2}, {0, 2}: {0, 0}}},
		{5, 3, 2, map[image.Point]image.Point{{0, 0}: {0, 0}, {1, 0}: {0, 1}, {0, 2}: {2, 0}}},
		{6, 3, 2, map[image.Point]image.Point{{0, 0}: {2, 0}, {1, 0}: {2, 1}, {0, 2}: {0, 0}}},
		{7, 3, 2, map[image.Point]image.Point{{0, 0}: {2, 1}, {1, 0}: {2, 0}, {0, 2}: {0, 1}}},
		{8, 3, 2, map[image.Point]image.Point{{0, 0}: {0, 1}, {1, 0}: {0, 0}, {0, 2}: {2, 1}}},
	} {
		t.Run(string(rune('0'+tc.orientation)), func(t *testing.T) {
			got := orientImage(source, tc.orientation)
			if got.Bounds().Dx() != tc.width || got.Bounds().Dy() != tc.height {
				t.Fatalf("orientation %d size = %dx%d, want %dx%d",
					tc.orientation, got.Bounds().Dx(), got.Bounds().Dy(), tc.width, tc.height)
			}
			for from, to := range tc.corners {
				if got.At(to.X, to.Y) != source.At(from.X, from.Y) {
					t.Fatalf("orientation %d: %v moved to %v as %v, want %v",
						tc.orientation, from, to, got.At(to.X, to.Y), source.At(from.X, from.Y))
				}
			}
		})
	}
}

func TestJPEGEXIFOrientationsAndBigEndian(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 6, 4))
	for _, orientation := range []uint16{2, 3, 4, 5, 6, 7, 8} {
		data := withEXIFOrientationOrder(t, img, orientation, binary.LittleEndian)
		if got := jpegOrientation(data); got != int(orientation) {
			t.Fatalf("EXIF orientation = %d, want %d", got, orientation)
		}
		normalized, err := normalizeJPEG(data, ".jpg")
		if err != nil {
			t.Fatalf("normalize orientation %d: %v", orientation, err)
		}
		if got := jpegOrientation(normalized); got != 1 {
			t.Fatalf("normalized orientation = %d, want 1", got)
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(normalized))
		if err != nil {
			t.Fatal(err)
		}
		wantWidth, wantHeight := 6, 4
		if orientation >= 5 {
			wantWidth, wantHeight = 4, 6
		}
		if config.Width != wantWidth || config.Height != wantHeight {
			t.Fatalf("orientation %d size = %dx%d, want %dx%d",
				orientation, config.Width, config.Height, wantWidth, wantHeight)
		}
	}

	bigEndian := withEXIFOrientationOrder(t, img, 7, binary.BigEndian)
	if got := jpegOrientation(bigEndian); got != 7 {
		t.Fatalf("big-endian EXIF orientation = %d, want 7", got)
	}
	normalized, err := normalizeJPEG(bigEndian, ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	if got := jpegOrientation(normalized); got != 1 {
		t.Fatalf("big-endian normalized orientation = %d, want 1", got)
	}
}

func TestJPEGEXIFCorruptInputsDoNotPanic(t *testing.T) {
	base := withEXIFOrientation(t, image.NewRGBA(image.Rect(0, 0, 4, 3)), 6)
	for length := 0; length <= len(base); length++ {
		_ = jpegOrientation(base[:length])
		_, _ = normalizeJPEG(base[:length], ".jpg")
	}
	corrupt := append([]byte(nil), base...)
	binary.BigEndian.PutUint16(corrupt[4:6], 0xffff)
	badHeader := append([]byte(nil), base...)
	copy(badHeader[6:12], []byte("broken"))
	for _, data := range [][]byte{nil, {0xff}, {0xff, 0xd8}, corrupt, badHeader} {
		_ = jpegOrientation(data)
		_, _ = normalizeJPEG(data, ".jpg")
	}
}

func TestDraftStagingAndMigration(t *testing.T) {
	stateDir := t.TempDir()
	docDir := t.TempDir()
	draftID := "draft:abc123"
	now := time.Date(2026, 12, 13, 9, 8, 7, 0, time.UTC)
	first, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 2, 2), ".png", now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 3, 1), ".png", now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if !pathWithin(first.Path, filepath.Join(stateDir, "draft-assets")) {
		t.Fatalf("draft picture %q is outside the draft staging folder", first.Path)
	}
	if first.MarkdownPath != filepath.Base(first.Path) {
		t.Fatalf("draft Markdown path = %q, want a leaf name", first.MarkdownPath)
	}
	keep := filepath.Join(docDir, "keep.png")
	if err := os.WriteFile(keep, testPNG(t, 1, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	markdown := "# Draft\n\n![](" + first.MarkdownPath + ")\n\n![](" + second.MarkdownPath + ")\n\n![](keep.png)\n"
	target := filepath.Join(docDir, "saved.md")
	rewritten, migrated, err := MigrateDraftAssets(markdown, draftID, stateDir, target, settings.ImageAssets)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 2 {
		t.Fatalf("migrated = %d, want 2", migrated)
	}
	for _, name := range []string{filepath.Base(first.Path), filepath.Base(second.Path)} {
		if !strings.Contains(rewritten, "![](assets/"+name+")") {
			t.Fatalf("rewritten Markdown lacks assets/%s:\n%s", name, rewritten)
		}
		if _, err := os.Stat(filepath.Join(docDir, "assets", name)); err != nil {
			t.Fatalf("migrated picture %s: %v", name, err)
		}
	}
	if !strings.Contains(rewritten, "![](keep.png)") {
		t.Fatalf("migration changed an unrelated link:\n%s", rewritten)
	}
	if _, err := os.Stat(filepath.Dir(first.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty draft folder survived migration: %v", err)
	}
	again, count, err := MigrateDraftAssets(rewritten, draftID, stateDir, target, settings.ImageAssets)
	if err != nil || count != 0 || again != rewritten {
		t.Fatalf("second migration = %d, %v, changed=%v", count, err, again != rewritten)
	}
}

func TestMigrateDraftKeepsUnreferencedAssets(t *testing.T) {
	stateDir := t.TempDir()
	draftID := "draft:plain"
	result, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 2, 2), ".png", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "saved.md")
	markdown := "# No pictures\n"
	rewritten, migrated, err := MigrateDraftAssets(markdown, draftID, stateDir, target, settings.ImageAssets)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 0 || rewritten != markdown {
		t.Fatalf("migration without references = %d, %q", migrated, rewritten)
	}
	if _, err := os.Stat(result.Path); err != nil {
		t.Fatalf("unreferenced draft asset was removed: %v", err)
	}
}

func TestMigrateDraftAssetCollisionDoesNotOverwrite(t *testing.T) {
	stateDir := t.TempDir()
	docDir := t.TempDir()
	draftID := "draft:collision"
	result, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 2, 2), ".png", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	assetsDir := filepath.Join(docDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(assetsDir, filepath.Base(result.Path))
	if err := os.WriteFile(existing, []byte("do not replace"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(docDir, "saved.md")
	rewritten, migrated, err := MigrateDraftAssets(
		"![]("+result.MarkdownPath+")\n", draftID, stateDir, target, settings.ImageAssets)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 1 {
		t.Fatalf("migrated = %d, want 1", migrated)
	}
	if !strings.Contains(rewritten, "-2.png") {
		t.Fatalf("collision was not renamed:\n%s", rewritten)
	}
	data, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "do not replace" {
		t.Fatal("migration overwrote an existing picture")
	}
}

func TestMigrateDraftSkipsMarkdownCode(t *testing.T) {
	stateDir := t.TempDir()
	docDir := t.TempDir()
	draftID := "draft:code-spans"
	result, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 2, 2), ".png", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(result.Path)
	markdown := "# Draft\n\n```md\n![](" + name + ")\n```\n\n~~~\n![](" + name + ")\n~~~\n\n" +
		"Inline `![](" + name + ")` stays.\n\nEscaped \\![](" + name + ") stays.\n\nReal ![](" + name + ")\n"
	target := filepath.Join(docDir, "saved.md")
	rewritten, migrated, err := MigrateDraftAssets(markdown, draftID, stateDir, target, settings.ImageAssets)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 1 {
		t.Fatalf("migrated = %d, want 1", migrated)
	}
	if got := strings.Count(rewritten, "![]("+name+")"); got != 4 {
		t.Fatalf("code and escaped references changed: kept %d, want 4\n%s", got, rewritten)
	}
	if !strings.Contains(rewritten, "![](assets/"+name+")") {
		t.Fatalf("real reference was not migrated:\n%s", rewritten)
	}
	if _, err := os.Stat(filepath.Join(docDir, "assets", name)); err != nil {
		t.Fatalf("migrated picture: %v", err)
	}
}

func TestMigrateDraftRejectsSymlinkedIntermediateDirectory(t *testing.T) {
	stateDir := t.TempDir()
	draftID := "draft:symlink"
	draftDir, err := DraftAssetDir(stateDir, draftID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(draftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	outsideImage := filepath.Join(outside, "photo.png")
	if err := os.WriteFile(outsideImage, testPNG(t, 2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(draftDir, "escape")); err != nil {
		t.Fatal(err)
	}
	markdown := "![](escape/photo.png)\n"
	target := filepath.Join(t.TempDir(), "saved.md")
	rewritten, migrated, err := MigrateDraftAssets(markdown, draftID, stateDir, target, settings.ImageAssets)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 0 || rewritten != markdown {
		t.Fatalf("symlink escaped the draft: migrated=%d\n%s", migrated, rewritten)
	}
	if _, err := os.Stat(outsideImage); err != nil {
		t.Fatalf("outside picture was moved: %v", err)
	}
}

func TestMoveFileDoesNotClobber(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.png")
	dst := filepath.Join(dir, "target.png")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := moveFile(src, dst); err == nil {
		t.Fatal("moveFile overwrote an existing target")
	}
	if data, err := os.ReadFile(src); err != nil || string(data) != "new" {
		t.Fatalf("source after failed move = %q, %v", data, err)
	}
	if data, err := os.ReadFile(dst); err != nil || string(data) != "old" {
		t.Fatalf("target after failed move = %q, %v", data, err)
	}
}

func TestDraftIDPathTraversalRejected(t *testing.T) {
	stateDir := t.TempDir()
	for _, draftID := range []string{"../escape", `..\escape`, "a/b", "..", ".", " bad", "bad\x00id"} {
		if _, err := DraftAssetDir(stateDir, draftID); !errors.Is(err, ErrInvalidDraftID) {
			t.Fatalf("DraftAssetDir(%q) error = %v, want ErrInvalidDraftID", draftID, err)
		}
		if _, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 1, 1), ".png", time.Now()); !errors.Is(err, ErrInvalidDraftID) {
			t.Fatalf("SaveBytes(%q) error = %v, want ErrInvalidDraftID", draftID, err)
		}
	}
	target := filepath.Join(t.TempDir(), "saved.md")
	if _, _, err := MigrateDraftAssets("![](x.png)", "../escape", stateDir, target, settings.ImageAssets); !errors.Is(err, ErrInvalidDraftID) {
		t.Fatalf("MigrateDraftAssets traversal error = %v", err)
	}
}

func TestMigrateIgnoresLinksOutsideDraft(t *testing.T) {
	stateDir := t.TempDir()
	docDir := t.TempDir()
	draftID := "draft:safe"
	if _, err := SaveBytes("", draftID, stateDir, settings.ImageAssets, testPNG(t, 1, 1), ".png", time.Now()); err != nil {
		t.Fatal(err)
	}
	markdown := "![](../../etc/passwd)\n![](https://example.com/a.png)\n![](/tmp/absolute.png)\n"
	target := filepath.Join(docDir, "saved.md")
	rewritten, migrated, err := MigrateDraftAssets(markdown, draftID, stateDir, target, settings.ImageAssets)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 0 || rewritten != markdown {
		t.Fatalf("outside links moved: %d, %q", migrated, rewritten)
	}
}

func withEXIFOrientation(t *testing.T, img image.Image, orientation uint16) []byte {
	t.Helper()
	return withEXIFOrientationOrder(t, img, orientation, binary.LittleEndian)
}

func withEXIFOrientationOrder(t *testing.T, img image.Image, orientation uint16, order binary.ByteOrder) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	tiff := make([]byte, 26)
	if order == binary.LittleEndian {
		copy(tiff[0:2], "II")
	} else {
		copy(tiff[0:2], "MM")
	}
	order.PutUint16(tiff[2:4], 42)
	order.PutUint32(tiff[4:8], 8)
	order.PutUint16(tiff[8:10], 1)
	order.PutUint16(tiff[10:12], exifOrientationTag)
	order.PutUint16(tiff[12:14], exifShortType)
	order.PutUint32(tiff[14:18], 1)
	order.PutUint16(tiff[18:20], orientation)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := make([]byte, 4, 4+len(payload))
	segment[0], segment[1] = 0xff, 0xe1
	binary.BigEndian.PutUint16(segment[2:4], uint16(2+len(payload)))
	segment = append(segment, payload...)
	raw := encoded.Bytes()
	out := make([]byte, 0, len(raw)+len(segment))
	out = append(out, raw[:2]...)
	out = append(out, segment...)
	out = append(out, raw[2:]...)
	return out
}

func similarColor(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	dr, dg, db := int(r>>8)-int(want.R), int(g>>8)-int(want.G), int(b>>8)-int(want.B)
	if dr < 0 {
		dr = -dr
	}
	if dg < 0 {
		dg = -dg
	}
	if db < 0 {
		db = -db
	}
	return dr < 48 && dg < 48 && db < 48
}
