package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/KurobaRemu/Runa/internal/settings"
)

type Strategy = settings.ImageAssetPolicy

const (
	StrategyAssets    = settings.ImageAssets
	StrategyDocAssets = settings.ImageDocAssets
	StrategyPathOnly  = settings.ImageKeepOriginal
)
const (
	assetDirPerm  = 0o755
	assetFilePerm = 0o644
	collisionMax  = 10_000
)

var ErrInvalidDraftID = errors.New("assets: invalid draft id")

type SaveResult struct{ Path, MarkdownPath string }

func DraftAssetDir(stateDir, draftID string) (string, error) {
	if err := validateDraftID(draftID); err != nil { return "", err }
	if strings.TrimSpace(stateDir) == "" { return "", errors.New("assets: empty state directory") }
	sum := sha256.Sum256([]byte(draftID))
	return filepath.Join(filepath.Clean(stateDir), "draft-assets", hex.EncodeToString(sum[:16])), nil
}

func SaveBytes(docPath, draftID, stateDir string, strategy Strategy, data []byte, ext string, now time.Time) (SaveResult, error) {
	if len(data) == 0 { return SaveResult{}, errors.New("assets: empty image data") }
	ext, err := normalizeExt(ext, data)
	if err != nil { return SaveResult{}, err }
	data, err = normalizeJPEG(data, ext)
	if err != nil { return SaveResult{}, err }
	dir, baseDir, err := assetDir(docPath, draftID, stateDir, strategy)
	if err != nil { return SaveResult{}, err }
	path, err := writeUnique(dir, data, ext, now)
	if err != nil { return SaveResult{}, err }
	return SaveResult{Path: path, MarkdownPath: markdownLink(baseDir, path)}, nil
}

func SaveFile(docPath, draftID, stateDir string, strategy Strategy, srcPath string, now time.Time) (SaveResult, error) {
	src, err := filepath.Abs(srcPath)
	if err != nil { return SaveResult{}, fmt.Errorf("assets: source path: %w", err) }
	info, err := os.Stat(src)
	if err != nil { return SaveResult{}, fmt.Errorf("assets: source image: %w", err) }
	if !info.Mode().IsRegular() { return SaveResult{}, fmt.Errorf("assets: source is not a regular file: %s", src) }
	data, err := os.ReadFile(src)
	if err != nil { return SaveResult{}, fmt.Errorf("assets: read source image: %w", err) }
	ext, err := normalizeExt(filepath.Ext(src), data)
	if err != nil { return SaveResult{}, err }
	if strategy == StrategyPathOnly {
		baseDir := filepath.Dir(src)
		if docPath == "" {
			dir, err := DraftAssetDir(stateDir, draftID)
			if err != nil { return SaveResult{}, err }
			baseDir = dir
		} else {
			absDoc, err := filepath.Abs(docPath)
			if err != nil { return SaveResult{}, fmt.Errorf("assets: document path: %w", err) }
			baseDir = filepath.Dir(absDoc)
		}
		return SaveResult{Path: src, MarkdownPath: markdownLink(baseDir, src)}, nil
	}
	dir, baseDir, err := assetDir(docPath, draftID, stateDir, strategy)
	if err != nil { return SaveResult{}, err }
	if pathWithin(src, dir) { return SaveResult{Path: src, MarkdownPath: markdownLink(baseDir, src)}, nil }
	data, err = normalizeJPEG(data, ext)
	if err != nil { return SaveResult{}, err }
	path, err := writeUnique(dir, data, ext, now)
	if err != nil { return SaveResult{}, err }
	return SaveResult{Path: path, MarkdownPath: markdownLink(baseDir, path)}, nil
}

func MigrateDraftAssets(markdown, draftID, stateDir, targetDocPath string, strategy Strategy) (string, int, error) {
	plan, err := planDraftAssets(markdown, draftID, stateDir, targetDocPath, strategy)
	if err != nil { return markdown, 0, err }
	if len(plan.moves) == 0 { return markdown, 0, nil }
	for i, move := range plan.moves {
		if err := moveFile(move.src, move.dst); err != nil {
			rollbackMoves(plan.moves[:i])
			return markdown, 0, fmt.Errorf("assets: migrate draft image: %w", err)
		}
	}
	cleanupDraftDirs(plan.stateDir, plan.draftDir)
	return plan.markdown, len(plan.moves), nil
}

type DraftAssetMigration struct {
	Markdown string
	Count    int

	draftDir string
	stateDir string
	sources  []string
	targets  []string
}

func PrepareDraftAssets(markdown, draftID, stateDir, targetDocPath string, strategy Strategy) (*DraftAssetMigration, error) {
	plan, err := planDraftAssets(markdown, draftID, stateDir, targetDocPath, strategy)
	if err != nil { return nil, err }
	migration := &DraftAssetMigration{Markdown: plan.markdown, Count: len(plan.moves), draftDir: plan.draftDir, stateDir: plan.stateDir}
	for i, move := range plan.moves {
		if err := copyFileExclusive(move.src, move.dst); err != nil {
			for _, copied := range plan.moves[:i] { _ = os.Remove(copied.dst) }
			return nil, fmt.Errorf("assets: stage draft image: %w", err)
		}
		migration.sources = append(migration.sources, move.src)
		migration.targets = append(migration.targets, move.dst)
	}
	return migration, nil
}

func (m *DraftAssetMigration) Commit() error {
	if m == nil { return nil }
	var firstErr error
	for _, source := range m.sources {
		if err := os.Remove(source); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil { firstErr = err }
	}
	cleanupDraftDirs(m.stateDir, m.draftDir)
	return firstErr
}

func (m *DraftAssetMigration) Rollback() error {
	if m == nil { return nil }
	var firstErr error
	dirs := map[string]bool{}
	for i := len(m.targets) - 1; i >= 0; i-- {
		target := m.targets[i]
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil { firstErr = err }
		dirs[filepath.Dir(target)] = true
	}
	for dir := range dirs { _ = os.Remove(dir) }
	return firstErr
}

type draftPlan struct {
	markdown string
	moves    []migration
	draftDir string
	stateDir string
}

func planDraftAssets(markdown, draftID, stateDir, targetDocPath string, strategy Strategy) (draftPlan, error) {
	draftDir, err := DraftAssetDir(stateDir, draftID)
	if err != nil { return draftPlan{}, err }
	if _, err := os.Stat(draftDir); errors.Is(err, os.ErrNotExist) {
		return draftPlan{markdown: markdown, stateDir: stateDir, draftDir: draftDir}, nil
	} else if err != nil { return draftPlan{}, fmt.Errorf("assets: inspect draft folder: %w", err) }
	if strings.TrimSpace(targetDocPath) == "" { return draftPlan{}, errors.New("assets: empty target document path") }
	target, err := filepath.Abs(targetDocPath)
	if err != nil { return draftPlan{}, fmt.Errorf("assets: target document path: %w", err) }
	docDir := filepath.Dir(target)
	targetDir := strategyDir(docDir, target, strategy)
	reserved := map[string]bool{}
	destinations := map[string]string{}
	var moves []migration
	var edits []replacement
	for _, ref := range markdownImageRefs(markdown) {
		src, ok := resolveDraftImage(ref.raw, draftDir)
		if !ok { continue }
		dst, ok := destinations[src]
		if !ok {
			dst, err = uniqueTarget(targetDir, filepath.Base(src), reserved)
			if err != nil { return draftPlan{}, err }
			destinations[src] = dst
			moves = append(moves, migration{src: src, dst: dst})
		}
		edits = append(edits, replacement{start: ref.start, end: ref.end, text: markdownLink(docDir, dst)})
	}
	if len(moves) == 0 { return draftPlan{markdown: markdown, stateDir: stateDir, draftDir: draftDir}, nil }
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := markdown
	for _, edit := range edits { out = out[:edit.start] + edit.text + out[edit.end:] }
	return draftPlan{markdown: out, moves: moves, stateDir: stateDir, draftDir: draftDir}, nil
}

func IsImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg": return true
	}
	return false
}

func assetDir(docPath, draftID, stateDir string, strategy Strategy) (dir, baseDir string, err error) {
	if strings.TrimSpace(docPath) == "" {
		draftDir, err := DraftAssetDir(stateDir, draftID)
		if err != nil { return "", "", err }
		return draftDir, draftDir, nil
	}
	doc, err := filepath.Abs(docPath)
	if err != nil { return "", "", fmt.Errorf("assets: document path: %w", err) }
	baseDir = filepath.Dir(doc)
	return strategyDir(baseDir, doc, strategy), baseDir, nil
}

func strategyDir(docDir, docPath string, strategy Strategy) string {
	if strategy == settings.ImageDocAssets {
		stem := strings.TrimSuffix(filepath.Base(docPath), filepath.Ext(docPath))
		if stem == "" || stem == "." { stem = "untitled" }
		return filepath.Join(docDir, stem+".assets")
	}
	return filepath.Join(docDir, "assets")
}

func validateDraftID(id string) error {
	if id == "" || id != strings.TrimSpace(id) { return fmt.Errorf("%w: %q", ErrInvalidDraftID, id) }
	if id == "." || id == ".." || strings.ContainsAny(id, `/\`) { return fmt.Errorf("%w: %q", ErrInvalidDraftID, id) }
	for _, r := range id {
		if r == 0 || r < 0x20 || r == 0x7f { return fmt.Errorf("%w: %q", ErrInvalidDraftID, id) }
	}
	if filepath.Base(id) != id || filepath.Clean(id) != id { return fmt.Errorf("%w: %q", ErrInvalidDraftID, id) }
	return nil
}

func normalizeExt(ext string, data []byte) (string, error) {
	ext = strings.ToLower(strings.TrimSpace(ext))
	ext = strings.TrimPrefix(ext, ".")
	switch ext {
	case "jpeg", "jpe": ext = "jpg"
	case "svg+xml": ext = "svg"
	case "": ext = sniffExt(data)
	}
	switch ext {
	case "png", "jpg", "gif", "webp", "svg": return "." + ext, nil
	}
	return "", fmt.Errorf("assets: unsupported image extension %q", ext)
}

func sniffExt(data []byte) string {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n": return "png"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff: return "jpg"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"): return "gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP": return "webp"
	}
	head := data
	if len(head) > 512 { head = head[:512] }
	text := strings.ToLower(strings.TrimSpace(string(head)))
	if strings.HasPrefix(text, "<svg") || strings.HasPrefix(text, "<?xml") && strings.Contains(text, "<svg") { return "svg" }
	return ""
}

func writeUnique(dir string, data []byte, ext string, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, assetDirPerm); err != nil { return "", fmt.Errorf("assets: create asset folder: %w", err) }
	stamp := now.Format("20060102-150405"); hash := contentHash(data)
	for n := 1; n <= collisionMax; n++ {
		name := stamp + "-" + hash
		if n > 1 { name += fmt.Sprintf("-%d", n) }
		path := filepath.Join(dir, name+ext)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, assetFilePerm)
		if errors.Is(err, os.ErrExist) { continue }
		if err != nil { return "", fmt.Errorf("assets: create image: %w", err) }
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			_ = os.Remove(path)
			if writeErr != nil { return "", fmt.Errorf("assets: write image: %w", writeErr) }
			return "", fmt.Errorf("assets: close image: %w", closeErr)
		}
		return path, nil
	}
	return "", errors.New("assets: too many image name collisions")
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

type migration struct{ src, dst string }
type replacement struct{ start, end int; text string }

func uniqueTarget(dir, name string, reserved map[string]bool) (string, error) {
	if err := os.MkdirAll(dir, assetDirPerm); err != nil { return "", fmt.Errorf("assets: create asset folder: %w", err) }
	ext := filepath.Ext(name); stem := strings.TrimSuffix(name, ext)
	for n := 1; n <= collisionMax; n++ {
		candidate := name
		if n > 1 { candidate = fmt.Sprintf("%s-%d%s", stem, n, ext) }
		path := filepath.Join(dir, candidate)
		if reserved[path] { continue }
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			reserved[path] = true
			return path, nil
		} else if err != nil { return "", fmt.Errorf("assets: inspect target image: %w", err) }
	}
	return "", errors.New("assets: too many target image name collisions")
}

func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), assetDirPerm); err != nil { return err }
	if err := os.Link(src, dst); err == nil {
		if err := os.Remove(src); err != nil { _ = os.Remove(dst); return err }
		return nil
	}
	if err := copyFileExclusive(src, dst); err != nil { return err }
	if err := os.Remove(src); err != nil { _ = os.Remove(dst); return err }
	return nil
}

func copyFileExclusive(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), assetDirPerm); err != nil { return err }
	input, err := os.Open(src)
	if err != nil { return err }
	defer input.Close()
	info, err := input.Stat()
	if err != nil { return err }
	if !info.Mode().IsRegular() { return fmt.Errorf("assets: source is not a regular file: %s", src) }
	output, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, assetFilePerm)
	if err != nil { return err }
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dst)
		if copyErr != nil { return copyErr }
		return closeErr
	}
	return nil
}

func rollbackMoves(moves []migration) {
	for i := len(moves) - 1; i >= 0; i-- { _ = moveFile(moves[i].dst, moves[i].src) }
}

func cleanupDraftDirs(stateDir, draftDir string) {
	_ = os.Remove(draftDir)
	if stateDir != "" { _ = os.Remove(filepath.Join(stateDir, "draft-assets")) }
}

func pathWithin(path, root string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
