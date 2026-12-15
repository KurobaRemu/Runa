package uiapp

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/KurobaRemu/Runa/internal/i18n"
	"github.com/KurobaRemu/Runa/internal/settings"
	"github.com/KurobaRemu/Runa/internal/shell"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	spellingDebounce = 350 * time.Millisecond
	spellingCapacity = 256
)

// SpellChecker is the spelling and grammar engine the editor uses. The
// default is mygo's system checker; tests inject their own.
type SpellChecker interface {
	Available() bool
	Check(text string, grammar bool) []mygo.TextIssue
	Guesses(text string, from, to int) []string
	Learn(word string)
}

type systemSpellChecker struct{}

func (systemSpellChecker) Available() bool { return mygo.Spelling.Available() }

func (systemSpellChecker) Check(text string, grammar bool) []mygo.TextIssue {
	return mygo.Spelling.Check(text, grammar)
}

func (systemSpellChecker) Guesses(text string, from, to int) []string {
	return mygo.Spelling.Guesses(text, from, to)
}

func (systemSpellChecker) Learn(word string) { mygo.Spelling.Learn(word) }

// spellingSession is one document's checker state. arena is the fixed slice
// the mounted rich editor holds: richtext copies EditorOptions on mount, so
// the marks are updated in place and the layout is nudged to read them again.
type spellingSession struct {
	ignored        map[string]bool
	marks          []richtext.SpellingMark
	arena          []richtext.SpellingMark
	source         string
	sourceVersion  uint64
	checkedVersion uint64
	checked        bool
	pendingVersion uint64
	grammar        bool
	gen            uint64
	version        uint64
	timer          *time.Timer
	pending        bool
	closed         bool
}

type spellingService struct {
	mu       sync.Mutex
	checker  SpellChecker
	spell    bool
	grammar  bool
	debounce time.Duration
	sessions map[string]*spellingSession
	post     func(string, func())
	onMarks  func(string, uint64, bool, []richtext.SpellingMark)
	closed   bool
}

func newSpellingService(checker SpellChecker, spell, grammar bool, post func(string, func()),
	onMarks func(string, uint64, bool, []richtext.SpellingMark)) *spellingService {
	if checker == nil {
		checker = systemSpellChecker{}
	}
	return &spellingService{checker: checker, spell: spell, grammar: grammar, debounce: spellingDebounce,
		sessions: map[string]*spellingSession{}, post: post, onMarks: onMarks}
}

func (s *spellingService) sessionLocked(key string) *spellingSession {
	st := s.sessions[key]
	if st == nil {
		st = &spellingSession{ignored: map[string]bool{}, arena: make([]richtext.SpellingMark, spellingCapacity)}
		s.sessions[key] = st
	}
	return st
}

// Options returns the spelling options for a newly mounted rich editor.
func (s *spellingService) Options(key string) richtext.SpellingOptions {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.spell {
		return richtext.SpellingOptions{}
	}
	st := s.sessionLocked(key)
	return richtext.SpellingOptions{Marks: st.arena, Version: st.version}
}

// Marks returns the current marks of a document.
func (s *spellingService) Marks(key string) []richtext.SpellingMark {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.sessions[key]
	if st == nil {
		return nil
	}
	return append([]richtext.SpellingMark(nil), st.marks...)
}

// Ignore suppresses word in the document's session and returns the marks
// that remain, for applying at once.
func (s *spellingService) Ignore(key, word string) []richtext.SpellingMark {
	norm := normalizeSpellingWord(word)
	s.mu.Lock()
	st := s.sessionLocked(key)
	if norm != "" {
		st.ignored[norm] = true
	}
	kept := make([]richtext.SpellingMark, 0, len(st.marks))
	for _, mark := range st.marks {
		if norm != "" && normalizeSpellingWord(spellingTextAt(st.source, mark)) == norm {
			continue
		}
		kept = append(kept, mark)
	}
	st.marks = kept
	st.version++
	s.fillArenaLocked(st)
	out := append([]richtext.SpellingMark(nil), kept...)
	s.mu.Unlock()
	return out
}

// Learn adds word to the system dictionary and reports whether it was asked.
func (s *spellingService) Learn(word string) {
	if s.checker == nil || normalizeSpellingWord(word) == "" {
		return
	}
	s.checker.Learn(strings.TrimSpace(word))
}

// Guesses returns the checker's ranked suggestions for text[from:to].
func (s *spellingService) Guesses(text string, from, to int) []string {
	if s.checker == nil || from < 0 || from >= to || to > len(text) {
		return nil
	}
	return s.checker.Guesses(text, from, to)
}

// Schedule asks for a check of source after the debounce.
func (s *spellingService) Schedule(key, source string, sourceVersion uint64) {
	s.schedule(key, source, sourceVersion, s.debounce, false)
}

// Recheck checks at once, as after learning a word or changing a preference.
func (s *spellingService) Recheck(key, source string, sourceVersion uint64) {
	s.schedule(key, source, sourceVersion, 0, true)
}

func (s *spellingService) schedule(key, source string, sourceVersion uint64, delay time.Duration, force bool) {
	s.mu.Lock()
	if s.closed || !s.spell {
		s.mu.Unlock()
		return
	}
	st := s.sessionLocked(key)
	if !force && ((st.checked && st.checkedVersion == sourceVersion) ||
		(st.pending && st.pendingVersion == sourceVersion)) {
		s.mu.Unlock()
		return
	}
	st.gen++
	gen := st.gen
	if st.timer != nil {
		st.timer.Stop()
		st.timer = nil
	}
	st.source, st.sourceVersion = source, sourceVersion
	st.grammar = s.grammar
	st.pending, st.pendingVersion = true, sourceVersion
	st.timer = time.AfterFunc(delay, func() { s.run(key, gen) })
	s.mu.Unlock()
}

func (s *spellingService) run(key string, gen uint64) {
	s.mu.Lock()
	st := s.sessions[key]
	if s.closed || st == nil || st.closed || st.gen != gen || !s.spell {
		s.mu.Unlock()
		return
	}
	st.timer = nil
	st.pending = false
	source, sourceVersion, grammar := st.source, st.sourceVersion, st.grammar
	ignored := make(map[string]bool, len(st.ignored))
	for word := range st.ignored {
		ignored[word] = true
	}
	s.mu.Unlock()
	marks := computeSpellingMarks(s.checker, source, grammar, ignored)
	s.finish(key, gen, sourceVersion, marks)
}

func (s *spellingService) finish(key string, gen, sourceVersion uint64, marks []richtext.SpellingMark) {
	s.mu.Lock()
	st := s.sessions[key]
	if s.closed || st == nil || st.closed || st.gen != gen || !s.spell {
		s.mu.Unlock()
		return
	}
	onMarks, post := s.onMarks, s.post
	s.mu.Unlock()
	out := append([]richtext.SpellingMark(nil), marks...)
	apply := func() {
		s.mu.Lock()
		st := s.sessions[key]
		if s.closed || st == nil || st.closed || st.gen != gen || !s.spell {
			s.mu.Unlock()
			return
		}
		if slices.Equal(st.marks, out) {
			st.checked = true
			st.checkedVersion = sourceVersion
			s.mu.Unlock()
			return
		}
		st.marks = out
		st.checked = true
		st.checkedVersion = sourceVersion
		st.version++
		s.fillArenaLocked(st)
		s.mu.Unlock()
		if onMarks != nil {
			onMarks(key, sourceVersion, true, out)
		}
	}
	if post != nil {
		post(key, apply)
		return
	}
	apply()
}

func (s *spellingService) fillArenaLocked(st *spellingSession) {
	for i := range st.arena {
		if i < len(st.marks) {
			st.arena[i] = st.marks[i]
		} else {
			st.arena[i] = richtext.SpellingMark{}
		}
	}
}

// Clear drops a document's marks and cancels its pending check.
func (s *spellingService) Clear(key string) {
	s.mu.Lock()
	st := s.sessionLocked(key)
	st.gen++
	if st.timer != nil {
		st.timer.Stop()
		st.timer = nil
	}
	st.pending, st.checkedVersion, st.checked = false, 0, false
	st.marks = nil
	st.version++
	s.fillArenaLocked(st)
	s.mu.Unlock()
}

// Configure applies the spell and grammar switches. It reports whether they
// changed, and a switch off clears every document's marks at once.
func (s *spellingService) Configure(spell, grammar bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.spell == spell && s.grammar == grammar {
		return false
	}
	s.spell, s.grammar = spell, grammar
	if !spell {
		for _, st := range s.sessions {
			st.gen++
			if st.timer != nil {
				st.timer.Stop()
				st.timer = nil
			}
			st.pending, st.checkedVersion, st.checked = false, 0, false
			st.marks = nil
			st.version++
			s.fillArenaLocked(st)
		}
	}
	return true
}

// Prune releases the state and timers of documents no longer open.
func (s *spellingService) Prune(open map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, st := range s.sessions {
		if open[key] {
			continue
		}
		st.closed = true
		st.gen++
		if st.timer != nil {
			st.timer.Stop()
			st.timer = nil
		}
		delete(s.sessions, key)
	}
}

// Close stops every timer and refuses later work.
func (s *spellingService) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for key, st := range s.sessions {
		st.closed = true
		st.gen++
		if st.timer != nil {
			st.timer.Stop()
			st.timer = nil
		}
		delete(s.sessions, key)
	}
}

func (s *spellingService) pendingTimers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, st := range s.sessions {
		if st.timer != nil {
			count++
		}
	}
	return count
}

// sourceSpan is a byte range the spell checker must not see.
type sourceSpan struct {
	from, to int
}

func computeSpellingMarks(checker SpellChecker, source string, grammar bool, ignored map[string]bool) []richtext.SpellingMark {
	if checker == nil || !checker.Available() || source == "" {
		return nil
	}
	masked, blocked := maskMarkdownSource(source)
	issues := checker.Check(masked, grammar)
	if len(issues) == 0 {
		return nil
	}
	marks := make([]richtext.SpellingMark, 0, min(len(issues), spellingCapacity))
	seen := map[[2]int]bool{}
	for _, issue := range issues {
		from, to := issue.From, issue.To
		if from < 0 || from >= to || to > len(source) {
			continue
		}
		if !utf8.ValidString(source[from:to]) || spellingBlocked(blocked, from, to) {
			continue
		}
		if ignored[normalizeSpellingWord(source[from:to])] {
			continue
		}
		key := [2]int{from, to}
		if seen[key] {
			continue
		}
		seen[key] = true
		marks = append(marks, richtext.SpellingMark{From: from, To: to, Grammar: issue.Grammar})
		if len(marks) == spellingCapacity {
			break
		}
	}
	sort.Slice(marks, func(i, j int) bool {
		if marks[i].From != marks[j].From {
			return marks[i].From < marks[j].From
		}
		return marks[i].To < marks[j].To
	})
	return marks
}

func spellingTextAt(source string, mark richtext.SpellingMark) string {
	if mark.From < 0 || mark.From >= mark.To || mark.To > len(source) {
		return ""
	}
	return source[mark.From:mark.To]
}

func normalizeSpellingWord(word string) string {
	word = strings.TrimFunc(strings.TrimSpace(word), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '-'
	})
	return strings.ToLower(word)
}

func spellingBlocked(blocked []sourceSpan, from, to int) bool {
	for _, span := range blocked {
		if span.from >= to {
			break
		}
		if from < span.to && to > span.from {
			return true
		}
	}
	return false
}

// maskMarkdownSource blanks fenced code blocks, inline code spans, HTML tags,
// link destinations and bare URLs. Bytes are replaced one for one, so the
// checker's byte offsets stay the source's.
func maskMarkdownSource(source string) (string, []sourceSpan) {
	fenced := fencedSourceSpans(source)
	var inline []sourceSpan
	for i := 0; i < len(source); {
		if span, ok := sourceSpanAt(fenced, i); ok {
			i = span.to
			continue
		}
		switch source[i] {
		case '\\':
			if i+1 < len(source) && isASCIIPunctuation(source[i+1]) {
				i += 2
			} else {
				i++
			}
		case '`':
			if end := inlineCodeEnd(source, i, fenced); end > i {
				inline = append(inline, sourceSpan{from: i, to: end})
				i = end
				continue
			}
			i++
		case '$':
			if end := mathSpanEnd(source, i); end > i {
				inline = append(inline, sourceSpan{from: i, to: end})
				i = end
				continue
			}
			i++
		case '<':
			if end := htmlTagEnd(source, i); end > i {
				inline = append(inline, sourceSpan{from: i, to: end})
				i = end
				continue
			}
			i++
		case ']':
			if end := linkDestinationEnd(source, i); end > i {
				inline = append(inline, sourceSpan{from: i + 2, to: end})
				i = end
				continue
			}
			i++
		case 'h':
			if end := bareURLEnd(source, i); end > i {
				inline = append(inline, sourceSpan{from: i, to: end})
				i = end
				continue
			}
			i++
		default:
			i++
		}
	}
	blocked := mergeSourceSpans(append(fenced, inline...))
	out := []byte(source)
	for _, span := range blocked {
		for i := max(span.from, 0); i < min(span.to, len(out)); i++ {
			if out[i] != '\n' && out[i] != '\r' {
				out[i] = ' '
			}
		}
	}
	return string(out), blocked
}

func sourceSpanAt(spans []sourceSpan, offset int) (sourceSpan, bool) {
	i := sort.Search(len(spans), func(i int) bool { return spans[i].to > offset })
	if i < len(spans) && spans[i].from <= offset {
		return spans[i], true
	}
	return sourceSpan{}, false
}

func mergeSourceSpans(spans []sourceSpan) []sourceSpan {
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].from != spans[j].from {
			return spans[i].from < spans[j].from
		}
		return spans[i].to < spans[j].to
	})
	out := make([]sourceSpan, 0, len(spans))
	for _, span := range spans {
		if span.from >= span.to {
			continue
		}
		if len(out) > 0 && span.from <= out[len(out)-1].to {
			if span.to > out[len(out)-1].to {
				out[len(out)-1].to = span.to
			}
			continue
		}
		out = append(out, span)
	}
	return out
}

func fencedSourceSpans(source string) []sourceSpan {
	var spans []sourceSpan
	start := 0
	inFence := false
	var fence byte
	fenceLen := 0
	for start <= len(source) {
		end := strings.IndexByte(source[start:], '\n')
		if end < 0 {
			end = len(source)
		} else {
			end += start + 1
		}
		line := source[start:end]
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		if !inFence && indent <= 3 {
			if ch, n, ok := fenceOpen(trimmed); ok {
				inFence, fence, fenceLen = true, ch, n
				spans = append(spans, sourceSpan{from: start, to: end})
				start = end
				continue
			}
		}
		if inFence {
			spans = append(spans, sourceSpan{from: start, to: end})
			if indent <= 3 && fenceClose(trimmed, fence, fenceLen) {
				inFence = false
			}
		}
		if end >= len(source) {
			break
		}
		start = end
	}
	return spans
}

func fenceOpen(line string) (byte, int, bool) {
	if len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return 0, 0, false
	}
	char := line[0]
	n := 0
	for n < len(line) && line[n] == char {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if char == '`' && strings.ContainsRune(line[n:], '`') {
		return 0, 0, false
	}
	return char, n, true
}

func fenceClose(line string, char byte, length int) bool {
	n := 0
	for n < len(line) && line[n] == char {
		n++
	}
	return n >= length && strings.TrimSpace(line[n:]) == ""
}

func inlineCodeEnd(source string, start int, fenced []sourceSpan) int {
	n := 0
	for start+n < len(source) && source[start+n] == '`' {
		n++
	}
	for i := start + n; i < len(source); i++ {
		if span, ok := sourceSpanAt(fenced, i); ok {
			i = span.to - 1
			continue
		}
		if source[i] != '`' {
			continue
		}
		end := i
		for end < len(source) && source[end] == '`' {
			end++
		}
		if end-i == n {
			return end
		}
		i = end - 1
	}
	return 0
}

func htmlTagEnd(source string, start int) int {
	if strings.HasPrefix(source[start:], "<!--") {
		if end := strings.Index(source[start+4:], "-->"); end >= 0 {
			return start + 4 + end + 3
		}
		return 0
	}
	if start+1 >= len(source) {
		return 0
	}
	next := source[start+1]
	if next != '!' && next != '?' && next != '/' && !isASCIILetter(next) {
		return 0
	}
	for i := start + 2; i < len(source); i++ {
		switch source[i] {
		case '\n':
			return 0
		case '\\':
			i++
		case '>':
			return i + 1
		}
	}
	return 0
}

func linkDestinationEnd(source string, closeBracket int) int {
	if closeBracket+1 >= len(source) || source[closeBracket+1] != '(' {
		return 0
	}
	depth := 1
	for i := closeBracket + 2; i < len(source); i++ {
		switch source[i] {
		case '\\':
			i++
		case '\n':
			if blankLineAt(source, i) {
				return 0
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

func mathSpanEnd(source string, start int) int {
	if start >= len(source) || source[start] != '$' {
		return 0
	}
	if start+1 < len(source) && source[start+1] == '$' {
		for i := start + 2; i+1 < len(source); i++ {
			if source[i] == '\\' && isASCIIPunctuation(source[i+1]) {
				i++
				continue
			}
			if source[i] == '$' && source[i+1] == '$' {
				return i + 2
			}
		}
		return 0
	}
	for i := start + 1; i < len(source); i++ {
		switch source[i] {
		case '\n', '\r':
			return 0
		case '\\':
			if i+1 < len(source) && isASCIIPunctuation(source[i+1]) {
				i++
			}
		case '$':
			if i == start+1 || (i+1 < len(source) && source[i+1] == '$') {
				return 0
			}
			return i + 1
		}
	}
	return 0
}

func blankLineAt(source string, newline int) bool {
	for i := newline + 1; i < len(source); i++ {
		switch source[i] {
		case ' ', '\t', '\r':
			continue
		case '\n':
			return true
		default:
			return false
		}
	}
	return true
}

func bareURLEnd(source string, start int) int {
	prefix := ""
	switch {
	case strings.HasPrefix(source[start:], "https://"):
		prefix = "https://"
	case strings.HasPrefix(source[start:], "http://"):
		prefix = "http://"
	default:
		return 0
	}
	if start > 0 && (isASCIILetter(source[start-1]) || isASCIIDigit(source[start-1])) {
		return 0
	}
	for i := start + len(prefix); i < len(source); i++ {
		switch source[i] {
		case ' ', '\t', '\n', '\r', '<', '>', '"', '\'':
			return i
		}
	}
	return len(source)
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

func isASCIIPunctuation(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// spellingAction is one item of a spelling context menu.
type spellingAction struct {
	label     string
	run       func()
	separator bool
}

func (h *windowHost) spellingActions(word string, guesses []string, replace func(string), learn, ignore func()) []spellingAction {
	if strings.TrimSpace(word) == "" {
		return nil
	}
	lang := h.ctrl.Language()
	var actions []spellingAction
	seen := map[string]bool{}
	for _, guess := range guesses {
		guess = strings.TrimSpace(guess)
		key := strings.ToLower(guess)
		if guess == "" || seen[key] {
			continue
		}
		seen[key] = true
		choice := guess
		actions = append(actions, spellingAction{label: guess, run: func() { replace(choice) }})
		if len(actions) == 5 {
			break
		}
	}
	if len(actions) > 0 {
		actions = append(actions, spellingAction{separator: true})
	}
	actions = append(actions,
		spellingAction{label: i18n.T(lang, i18n.SpellingLearn), run: learn},
		spellingAction{label: i18n.T(lang, i18n.SpellingIgnore), run: ignore})
	return actions
}

func (h *windowHost) spellingOptions(key string, md *shell.ManagedDoc) richtext.SpellingOptions {
	pal := h.pal.Peek()
	options := h.spelling.Options(key)
	options.ErrorColor = pal.SpellError
	options.GrammarColor = pal.Accent
	options.Menu = func(m *ui.Menu, mark richtext.SpellingMark) {
		h.richSpellingMenu(m, key, md, mark)
	}
	return options
}

func (h *windowHost) richSpellingMenu(m *ui.Menu, key string, md *shell.ManagedDoc, mark richtext.SpellingMark) {
	if md == nil || md.Doc == nil || !h.ctrl.Config().SpellCheck {
		return
	}
	source := md.Doc.Source()
	word := spellingTextAt(source, mark)
	if word == "" {
		return
	}
	guesses := h.spelling.Guesses(source, mark.From, mark.To)
	actions := h.spellingActions(word, guesses,
		func(guess string) { h.replaceRichSpelling(key, md, mark, guess) },
		func() { h.learnSpelling(key, md, word) },
		func() { h.ignoreSpelling(key, word) })
	if len(actions) == 0 {
		return
	}
	h.styleMenu(m)
	m.Separator()
	for _, action := range actions {
		if action.separator {
			m.Separator()
			continue
		}
		m.Item(action.label).OnClick(action.run)
	}
}

func (h *windowHost) replaceRichSpelling(key string, md *shell.ManagedDoc, mark richtext.SpellingMark, guess string) {
	if md == nil || md.Doc == nil {
		return
	}
	if err := md.Doc.ReplaceSource(mark.From, mark.To, guess); err != nil {
		h.ctrl.recordErr(err)
		return
	}
	h.ctrl.RichChanged(key)
	h.clearSpelling(key)
	h.scheduleSpelling(key, md)
}

func (h *windowHost) learnSpelling(key string, md *shell.ManagedDoc, word string) {
	h.spelling.Learn(word)
	h.recheckSpelling(key, md)
}

func (h *windowHost) ignoreSpelling(key, word string) {
	marks := h.spelling.Ignore(key, word)
	h.applySpellingMarks(key, marks)
}

func (h *windowHost) sourceSpellingMenu(m *ui.Menu, key string, session *richtext.SourceModeSession) {
	if session == nil || session.Buffer == nil || !h.ctrl.Config().SpellCheck {
		return
	}
	caret := session.State.Selection().Head
	diags := session.State.Diagnostics()
	var hit *editor.Diagnostic
	for i := range diags {
		if diags[i].Source != "spelling" || diags[i].Start > caret || caret > diags[i].End {
			continue
		}
		if hit == nil || diags[i].End-diags[i].Start < hit.End-hit.Start {
			hit = &diags[i]
		}
	}
	if hit == nil {
		return
	}
	text := session.Buffer.String()
	if hit.Start < 0 || hit.Start >= hit.End || hit.End > len(text) {
		return
	}
	word := text[hit.Start:hit.End]
	guesses := h.spelling.Guesses(text, hit.Start, hit.End)
	md := h.ctrl.Document(key)
	actions := h.spellingActions(word, guesses,
		func(guess string) {
			if !session.Active() || md == nil || md.Doc == nil {
				return
			}
			session.Buffer.Edit(editor.Edit{Start: hit.Start, End: hit.End, Text: guess})
			_ = session.Sync()
			h.ctrl.RichChanged(key)
			h.clearSpelling(key)
			h.scheduleSpelling(key, md)
		},
		func() { h.learnSpelling(key, md, word) },
		func() { h.ignoreSpelling(key, word) })
	if len(actions) == 0 {
		return
	}
	h.styleMenu(m)
	for _, action := range actions {
		if action.separator {
			m.Separator()
			continue
		}
		m.Item(action.label).OnClick(action.run)
	}
}

func (h *windowHost) scheduleSpelling(key string, md *shell.ManagedDoc) {
	if md == nil || md.Doc == nil {
		return
	}
	h.spelling.Schedule(key, md.Doc.Source(), md.Doc.SourceVersion())
}

func (a *App) scheduleSpelling(key string) {
	md := a.ctrl.Document(key)
	if md == nil || md.Doc == nil {
		return
	}
	a.spelling.Schedule(key, md.Doc.Source(), md.Doc.SourceVersion())
}

func (h *windowHost) recheckSpelling(key string, md *shell.ManagedDoc) {
	if md == nil || md.Doc == nil {
		return
	}
	h.spelling.Recheck(key, md.Doc.Source(), md.Doc.SourceVersion())
}

func (h *windowHost) ensureSpellCheck(key string, md *shell.ManagedDoc) {
	if md == nil || md.Doc == nil {
		return
	}
	h.spelling.Schedule(key, md.Doc.Source(), md.Doc.SourceVersion())
}

func (h *windowHost) clearSpelling(key string) {
	h.spelling.Clear(key)
	h.applySpellingMarks(key, nil)
}

func (h *windowHost) applySpellingMarks(key string, marks []richtext.SpellingMark) {
	h.App.spellingMarksChanged(key, 0, false, marks)
}

func (h *windowHost) applySpellingDiagnostics(key string, session *richtext.SourceModeSession) {
	if session == nil {
		return
	}
	session.SetSpellingDiagnostics(h.spelling.Marks(key))
}

// spellingMarksChanged applies a completed check to every view of a document.
// It runs on the UI thread, posted by the checker's worker.
func (a *App) spellingMarksChanged(key string, sourceVersion uint64, checkVersion bool,
	marks []richtext.SpellingMark) {
	md := a.ctrl.Document(key)
	if md == nil || md.Doc == nil {
		return
	}
	if checkVersion && md.Doc.SourceVersion() != sourceVersion {
		previous := a.spelling.Marks(key)
		a.spelling.Clear(key)
		if len(previous) > 0 {
			if session := md.SourceSession(); session != nil && session.Active() {
				session.SetSpellingDiagnostics(nil)
			}
			a.invalidateEditorLayout()
			a.repaintSpellingViews()
		}
		return
	}
	if session := md.SourceSession(); session != nil && session.Active() {
		session.SetSpellingDiagnostics(marks)
	}
	a.invalidateEditorLayout()
	a.repaintSpellingViews()
}

func (a *App) repaintSpellingViews() {
	for _, host := range a.hostsList() {
		for id, ed := range host.editors {
			if host.sourceEditors[id] {
				ed.Relayout()
			} else {
				ed.Repaint()
			}
		}
	}
}

// invalidateEditorLayout makes the rich editors lay their paragraphs out
// again. Their options, and the spelling marks in them, are read once when
// the editor mounts; a new code-theme pointer changes the layout key, so the
// editor reads the marks updated in place without remounting or losing its
// scroll, selection or transient empty paragraph.
func (a *App) invalidateEditorLayout() {
	rt := a.rt
	if rt == nil || rt.CodeColors == nil {
		return
	}
	copy := *rt.CodeColors
	rt.CodeColors = &copy
}

func (a *App) openDocuments() map[string]*shell.ManagedDoc {
	out := map[string]*shell.ManagedDoc{}
	for _, win := range a.ctrl.Snapshot() {
		for _, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				if md := a.ctrl.Document(key); md != nil {
					out[key] = md
				}
			}
		}
	}
	return out
}

func (a *App) pruneSpelling() {
	open := map[string]bool{}
	for _, win := range a.ctrl.Snapshot() {
		for _, tab := range win.Tabs {
			for _, key := range tab.DocKeys() {
				open[key] = true
			}
		}
	}
	a.spelling.Prune(open)
}

func (a *App) applySpellingSettings(previous, next settings.Settings) {
	if previous.SpellCheck == next.SpellCheck && previous.GrammarCheck == next.GrammarCheck {
		return
	}
	if !a.spelling.Configure(next.SpellCheck, next.GrammarCheck) {
		return
	}
	for key, md := range a.openDocuments() {
		if !next.SpellCheck {
			a.spelling.Clear(key)
			a.spellingMarksChanged(key, 0, false, nil)
			continue
		}
		a.spelling.Recheck(key, md.Doc.Source(), md.Doc.SourceVersion())
	}
}
