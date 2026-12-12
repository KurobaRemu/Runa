package shell

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/richtext"
)

// ErrDocNotFound is returned when a pool operation names an unknown key.
var ErrDocNotFound = errors.New("shell: document not found")

// ErrDocExists is returned when a rename would overwrite another pool entry.
var ErrDocExists = errors.New("shell: document already exists")

// ErrNoDocumentPath is returned by Save for draft documents.
var ErrNoDocumentPath = errors.New("shell: document has no disk path")

// Loader loads a document for a key that the pool has not opened yet. The
// key is a canonical disk path, a draft:<uuid> key, or an opaque app key.
type Loader func(key string) (*richtext.Document, error)

// RenameHook is called after a pool rename with the old and new keys. It is
// called without the pool lock held.
type RenameHook func(oldKey, newKey string)

// ManagedDoc is one open document shared by every pane that references it.
// Its Document is safe for concurrent use; the pool guards the reference
// count and the metadata around it.
type ManagedDoc struct {
	// Key is the pool key: a canonical absolute path or draft:<uuid>.
	Key string
	// Path is the canonical disk path, empty for an Untitled draft.
	Path string
	// BaseDir is the directory relative links and assets resolve against.
	BaseDir string
	// Doc is the shared Markdown document and undo history.
	Doc *richtext.Document

	mu                sync.Mutex
	refs              int
	dirty             bool
	externallyDeleted bool
	savedVersion      string
	draft             bool
	session           *richtext.SourceModeSession
}

// Refs returns the number of panes or closed-tab entries holding the doc.
func (m *ManagedDoc) Refs() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.refs
}

// Dirty reports whether the document has changes not yet written to disk.
func (m *ManagedDoc) Dirty() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dirty
}

// ExternallyDeleted reports whether the backing file disappeared under the
// open document. The in-memory document is kept so ⌘S can write it back.
func (m *ManagedDoc) ExternallyDeleted() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.externallyDeleted
}

// SavedVersion returns the content hash recorded at the last open or save.
func (m *ManagedDoc) SavedVersion() string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.savedVersion
}

// Draft reports whether the document is an Untitled draft.
func (m *ManagedDoc) Draft() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.draft
}

// CanonicalKey returns the document's current pool key. RenamePath updates
// the key under the metadata lock, so callers outside the pool must use this
// accessor instead of reading Key directly while another goroutine renames.
func (m *ManagedDoc) CanonicalKey() string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Key
}

// Title returns the tab title for the document.
func (m *ManagedDoc) Title() string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	path, draft := m.Path, m.draft
	m.mu.Unlock()
	if draft || path == "" {
		return "Untitled"
	}
	return filepath.Base(path)
}

// SourceSession returns the shared lazy source-mode session. It is created
// on first use and always returns the same pointer.
func (m *ManagedDoc) SourceSession() *richtext.SourceModeSession {
	if m == nil || m.Doc == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session == nil {
		m.session = richtext.NewSourceModeSession(m.Doc)
	}
	return m.session
}

func (m *ManagedDoc) setDirty(dirty bool) {
	m.mu.Lock()
	m.dirty = dirty
	m.mu.Unlock()
}

func (m *ManagedDoc) markSaved() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dirty = false
	m.externallyDeleted = false
	m.savedVersion = contentHash(m.Doc.Source())
}

// DocumentPool canonicalizes disk paths, shares one Document per real file,
// and ref-counts open panes. All methods are safe for concurrent use.
type DocumentPool struct {
	mu      sync.Mutex
	docs    map[string]*ManagedDoc
	aliases map[string]string // dev:ino -> canonical pool key
	loader  Loader
	hooks   []RenameHook
}

// NewDocumentPool returns an empty pool with the default disk loader.
func NewDocumentPool() *DocumentPool {
	return &DocumentPool{
		docs:    map[string]*ManagedDoc{},
		aliases: map[string]string{},
		loader:  defaultLoader,
	}
}

// SetLoader replaces the loader used for documents not in the pool.
func (p *DocumentPool) SetLoader(loader Loader) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if loader == nil {
		loader = defaultLoader
	}
	p.loader = loader
}

// AddRenameHook registers a callback for successful RenamePath calls.
func (p *DocumentPool) AddRenameHook(hook RenameHook) {
	if hook == nil {
		return
	}
	p.mu.Lock()
	p.hooks = append(p.hooks, hook)
	p.mu.Unlock()
}

// Open canonicalizes path and acquires the shared document, loading it from
// disk when this is the first reference.
func (p *DocumentPool) Open(path string) (*ManagedDoc, error) {
	canonical, err := CanonicalPath(path)
	if err != nil {
		return nil, err
	}
	return p.acquirePath(canonical, "", false)
}

// OpenContent acquires a path with explicit bytes, for tests, session restore
// and Hot Exit recovery. If the document is already open, its content wins.
func (p *DocumentPool) OpenContent(path, content string) (*ManagedDoc, error) {
	canonical, err := CanonicalPath(path)
	if err != nil {
		return nil, err
	}
	return p.acquirePath(canonical, content, true)
}

// NewDraft creates an Untitled document with a random draft:<uuid> key.
func (p *DocumentPool) NewDraft(content string) (*ManagedDoc, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return nil, fmt.Errorf("shell: draft id: %w", err)
	}
	key := "draft:" + hex.EncodeToString(buf[:])
	p.mu.Lock()
	defer p.mu.Unlock()
	if existing := p.docs[key]; existing != nil {
		return existing, nil
	}
	doc := richtext.NewMarkdownDocument(content)
	md := &ManagedDoc{
		Key:     key,
		Doc:     doc,
		refs:    1,
		draft:   true,
		BaseDir: "",
	}
	md.savedVersion = contentHash(content)
	p.docs[key] = md
	return md, nil
}

// Acquire increments the reference count for key, loading the document when
// needed. Disk-like keys are canonicalized first; opaque keys are loaded
// through the configured Loader as-is.
func (p *DocumentPool) Acquire(key string) (*ManagedDoc, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("shell: empty document key")
	}
	if IsDraftKey(key) {
		return p.acquireOpaque(key, "", false)
	}
	if pathLike(key) {
		canonical, err := CanonicalPath(key)
		if err != nil {
			return nil, err
		}
		return p.acquirePath(canonical, "", false)
	}
	return p.acquireOpaque(key, "", false)
}

// NormalizeKey canonicalizes a disk key the way Acquire would, without
// opening the document. Draft and opaque keys pass through unchanged.
func (p *DocumentPool) NormalizeKey(key string) (string, error) {
	if IsDraftKey(key) || !pathLike(key) {
		return key, nil
	}
	return CanonicalPath(key)
}

func (p *DocumentPool) acquireOpaque(key, content string, explicit bool) (*ManagedDoc, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if md := p.docs[key]; md != nil {
		md.mu.Lock()
		md.refs++
		md.mu.Unlock()
		return md, nil
	}
	var doc *richtext.Document
	var err error
	if explicit {
		doc = richtext.NewMarkdownDocument(content)
	} else {
		doc, err = p.loader(key)
		if err != nil {
			return nil, err
		}
	}
	if doc == nil {
		doc = richtext.NewMarkdownDocument("")
	}
	md := &ManagedDoc{Key: key, Doc: doc, refs: 1, draft: IsDraftKey(key)}
	md.savedVersion = contentHash(doc.Source())
	p.docs[key] = md
	return md, nil
}

func (p *DocumentPool) acquirePath(canonical, content string, explicit bool) (*ManagedDoc, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if md := p.docs[canonical]; md != nil {
		md.mu.Lock()
		md.refs++
		md.mu.Unlock()
		return md, nil
	}
	if identity, ok := fileIdentity(canonical); ok {
		if key, found := p.aliases[identity]; found {
			if md := p.docs[key]; md != nil {
				md.mu.Lock()
				md.refs++
				md.mu.Unlock()
				return md, nil
			}
		}
	}
	var doc *richtext.Document
	var err error
	if explicit {
		doc = richtext.NewMarkdownDocument(content)
	} else {
		doc, err = p.loader(canonical)
		if err != nil {
			return nil, err
		}
	}
	if doc == nil {
		doc = richtext.NewMarkdownDocument("")
	}
	md := &ManagedDoc{
		Key:     canonical,
		Path:    canonical,
		BaseDir: filepath.Dir(canonical),
		Doc:     doc,
		refs:    1,
	}
	md.savedVersion = contentHash(doc.Source())
	p.docs[canonical] = md
	if identity, ok := fileIdentity(canonical); ok {
		p.aliases[identity] = canonical
	}
	return md, nil
}

// Get returns the open document for key without changing its reference count.
func (p *DocumentPool) Get(key string) *ManagedDoc {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.docs[key]
}

// RefCount returns the reference count for key, zero when it is not open.
func (p *DocumentPool) RefCount(key string) int {
	p.mu.Lock()
	md := p.docs[key]
	p.mu.Unlock()
	if md == nil {
		return 0
	}
	return md.Refs()
}

// Release drops one reference, closing the document when it reaches zero.
func (p *DocumentPool) Release(key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	md := p.docs[key]
	if md == nil {
		return fmt.Errorf("%w: %s", ErrDocNotFound, key)
	}
	md.mu.Lock()
	md.refs--
	refs := md.refs
	md.mu.Unlock()
	if refs > 0 {
		return nil
	}
	delete(p.docs, key)
	for alias, target := range p.aliases {
		if target == key {
			delete(p.aliases, alias)
		}
	}
	return nil
}

// Keys returns the open keys, sorted.
func (p *DocumentPool) Keys() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	keys := make([]string, 0, len(p.docs))
	for key := range p.docs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// RenamePath moves an open document to newPath without replacing its
// Document, so undo history survives. Pane keys are updated through hooks.
func (p *DocumentPool) RenamePath(oldKey, newPath string) (string, error) {
	if pathLike(oldKey) {
		canonical, err := CanonicalPath(oldKey)
		if err == nil {
			oldKey = canonical
		}
	}
	newKey, err := CanonicalPath(newPath)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	md := p.docs[oldKey]
	if md == nil {
		p.mu.Unlock()
		return "", fmt.Errorf("%w: %s", ErrDocNotFound, oldKey)
	}
	if newKey == oldKey {
		p.mu.Unlock()
		return oldKey, nil
	}
	if other := p.docs[newKey]; other != nil && other != md {
		p.mu.Unlock()
		return "", fmt.Errorf("%w: %s", ErrDocExists, newKey)
	}
	delete(p.docs, oldKey)
	p.docs[newKey] = md
	for alias, target := range p.aliases {
		if target == oldKey {
			delete(p.aliases, alias)
		}
	}
	if identity, ok := fileIdentity(newKey); ok {
		p.aliases[identity] = newKey
	}
	md.mu.Lock()
	md.Key = newKey
	md.Path = newKey
	md.BaseDir = filepath.Dir(newKey)
	md.draft = false
	md.mu.Unlock()
	hooks := append([]RenameHook(nil), p.hooks...)
	p.mu.Unlock()
	for _, hook := range hooks {
		hook(oldKey, newKey)
	}
	return newKey, nil
}

// MarkExternallyDeleted keeps the in-memory document and marks it dirty so a
// save can rescue the file.
func (p *DocumentPool) MarkExternallyDeleted(key string) error {
	md := p.Get(key)
	if md == nil {
		return fmt.Errorf("%w: %s", ErrDocNotFound, key)
	}
	md.mu.Lock()
	md.externallyDeleted = true
	md.dirty = true
	md.mu.Unlock()
	return nil
}

// SetDirty sets the dirty flag, for an editor that observed a change.
func (p *DocumentPool) SetDirty(key string, dirty bool) error {
	md := p.Get(key)
	if md == nil {
		return fmt.Errorf("%w: %s", ErrDocNotFound, key)
	}
	md.setDirty(dirty)
	return nil
}

// MarkSaved records the current document as the saved version.
func (p *DocumentPool) MarkSaved(key string) error {
	md := p.Get(key)
	if md == nil {
		return fmt.Errorf("%w: %s", ErrDocNotFound, key)
	}
	md.markSaved()
	return nil
}

// Save writes the document to its path atomically and records it as saved.
func (p *DocumentPool) Save(key string) error {
	md := p.Get(key)
	if md == nil {
		return fmt.Errorf("%w: %s", ErrDocNotFound, key)
	}
	md.mu.Lock()
	path := md.Path
	md.mu.Unlock()
	if path == "" {
		return ErrNoDocumentPath
	}
	if err := atomicWriteFile(path, []byte(md.Doc.Source()), 0o644); err != nil {
		return err
	}
	md.markSaved()
	return nil
}

// SyncSource enters the shared source session when needed and synchronizes
// its buffer with the rich document.
func (p *DocumentPool) SyncSource(key string) error {
	md := p.Get(key)
	if md == nil {
		return fmt.Errorf("%w: %s", ErrDocNotFound, key)
	}
	session := md.SourceSession()
	if session == nil {
		return errors.New("shell: document has no source session")
	}
	if !session.Active() {
		if err := session.Enter(); err != nil {
			return err
		}
	}
	return session.Sync()
}

// CanonicalPath returns a clean absolute path, resolving symlinks when the
// path exists.
func CanonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("shell: canonical path: %w", err)
	}
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = filepath.Clean(resolved)
	} else if resolvedDir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(resolvedDir, filepath.Base(abs))
	}
	return abs, nil
}

// IsDraftKey reports whether key names an Untitled draft.
func IsDraftKey(key string) bool { return strings.HasPrefix(key, "draft:") }

func pathLike(key string) bool {
	if IsDraftKey(key) || strings.TrimSpace(key) == "" {
		return false
	}
	if filepath.IsAbs(key) {
		return true
	}
	if strings.HasPrefix(key, "./") || strings.HasPrefix(key, "../") || strings.HasPrefix(key, "~") {
		return true
	}
	if _, err := os.Stat(key); err == nil {
		return true
	}
	ext := strings.ToLower(filepath.Ext(key))
	return ext == ".md" || ext == ".markdown" || ext == ".mdown" || ext == ".txt"
}

func defaultLoader(key string) (*richtext.Document, error) {
	if IsDraftKey(key) || !pathLike(key) {
		return richtext.NewMarkdownDocument(""), nil
	}
	data, err := os.ReadFile(key)
	if err != nil {
		return nil, fmt.Errorf("shell: read %s: %w", key, err)
	}
	return richtext.NewMarkdownDocument(string(data)), nil
}

func contentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("shell: make save directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".runa-save-*")
	if err != nil {
		return fmt.Errorf("shell: create save file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("shell: write save file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("shell: chmod save file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("shell: sync save file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("shell: close save file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("shell: replace %s: %w", path, err)
	}
	return nil
}
