// Package keymap is Runa's single source of truth for command IDs, default
// shortcuts, menu structure, keycap formatting and command search. Menus,
// the command palette and keyboard dispatch all read this package.
package keymap

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// CommandID identifies one app command.
type CommandID string

// File, window and tab commands.
const (
	CmdNewTab             CommandID = "file.new_tab"
	CmdNewWindow          CommandID = "file.new_window"
	CmdOpenFile           CommandID = "file.open_file"
	CmdOpenFolder         CommandID = "file.open_folder"
	CmdSave               CommandID = "file.save"
	CmdSaveAs             CommandID = "file.save_as"
	CmdExportHTML         CommandID = "file.export_html"
	CmdExportPDF          CommandID = "file.export_pdf"
	CmdClosePaneOrTab     CommandID = "file.close_pane_or_tab"
	CmdCloseWindow        CommandID = "file.close_window"
	CmdReopenClosedTab    CommandID = "file.reopen_closed_tab"
	CmdSplitRight         CommandID = "view.split_right"
	CmdSplitDown          CommandID = "view.split_down"
	CmdSplitDualMode      CommandID = "view.split_dual_mode"
	CmdMoveTabToNewWindow CommandID = "window.move_tab_to_new_window"
	CmdMergeAllWindows    CommandID = "window.merge_all"
)

// Navigation and palette commands.
const (
	CmdQuickOpen      CommandID = "navigation.quick_open"
	CmdJumpHeading    CommandID = "navigation.jump_heading"
	CmdCommandPalette CommandID = "navigation.command_palette"
	CmdGlobalSearch   CommandID = "navigation.global_search"
	CmdFind           CommandID = "edit.find"
	CmdFindReplace    CommandID = "edit.find_replace"
)

// Sidebar and view commands.
const (
	CmdToggleSidebar     CommandID = "view.toggle_sidebar"
	CmdSidebarFiles      CommandID = "view.sidebar_files"
	CmdSidebarOutline    CommandID = "view.sidebar_outline"
	CmdToggleShowIgnored CommandID = "view.toggle_show_ignored"
	CmdToggleSourceMode  CommandID = "view.toggle_source_mode"
	CmdToggleTypewriter  CommandID = "view.toggle_typewriter"
	CmdToggleFocusMode   CommandID = "view.toggle_focus_mode"
)

// App, zoom and settings commands.
const (
	CmdPreferences CommandID = "app.preferences"
	CmdZoomIn      CommandID = "view.zoom_in"
	CmdZoomOut     CommandID = "view.zoom_out"
	CmdZoomReset   CommandID = "view.zoom_reset"
)

// Modifiers is a bit set of macOS modifier keys.
type Modifiers uint8

const (
	ModCmd Modifiers = 1 << iota
	ModAlt
	ModShift
	ModCtrl
)

// Key is a physical key plus its modifiers.
type Key struct {
	Mods Modifiers
	Code string
}

// K builds a key.
func K(mods Modifiers, code string) Key { return Key{Mods: mods, Code: code} }

// Scope narrows where a binding applies.
type Scope string

const (
	ScopeGlobal  Scope = "global"
	ScopeEditor  Scope = "editor"
	ScopeSidebar Scope = "sidebar"
	ScopePalette Scope = "palette"
	ScopeWindow  Scope = "window"
)

// Binding is one key-to-command mapping.
type Binding struct {
	Command CommandID `json:"command"`
	Key     Key       `json:"key"`
	Scope   Scope     `json:"scope"`
	When    string    `json:"when,omitempty"`
}

// Keymap is immutable: New copies its bindings and exposes only copies.
type Keymap struct {
	bindings []Binding
}

// New returns an immutable keymap of bindings.
func New(bindings []Binding) *Keymap {
	return &Keymap{bindings: append([]Binding(nil), bindings...)}
}

// Bindings returns a copy of the bindings.
func (k *Keymap) Bindings() []Binding {
	if k == nil {
		return nil
	}
	return append([]Binding(nil), k.bindings...)
}

// Lookup returns the command for a key in a scope. An exact scope wins over a
// global binding.
func (k *Keymap) Lookup(key Key, scope Scope) (CommandID, bool) {
	if k == nil {
		return "", false
	}
	var global CommandID
	foundGlobal := false
	for _, binding := range k.bindings {
		if !sameKey(binding.Key, key) {
			continue
		}
		if binding.Scope == scope {
			return binding.Command, true
		}
		if binding.Scope == ScopeGlobal && !foundGlobal {
			global = binding.Command
			foundGlobal = true
		}
	}
	return global, foundGlobal
}

// Shortcut returns the first formatted shortcut for a command.
func (k *Keymap) Shortcut(command CommandID) (string, bool) {
	if k == nil {
		return "", false
	}
	for _, binding := range k.bindings {
		if binding.Command == command {
			return k.FormatKey(binding.Key), true
		}
	}
	return "", false
}

// Validate rejects duplicate shortcuts in overlapping scopes. Global
// overlaps every scope; equal non-global scopes overlap each other.
func (k *Keymap) Validate() error {
	if k == nil {
		return nil
	}
	for i := 0; i < len(k.bindings); i++ {
		for j := i + 1; j < len(k.bindings); j++ {
			a, b := k.bindings[i], k.bindings[j]
			if !sameKey(a.Key, b.Key) {
				continue
			}
			if scopesOverlap(a.Scope, b.Scope) {
				return fmt.Errorf("keymap: %s and %s share %s in overlapping scopes %s/%s",
					a.Command, b.Command, k.FormatKey(a.Key), a.Scope, b.Scope)
			}
		}
	}
	return nil
}

// FormatKey renders a macOS keycap string such as ⌘⇧P.
func (k *Keymap) FormatKey(key Key) string {
	var b strings.Builder
	if key.Mods&ModCmd != 0 {
		b.WriteString("⌘")
	}
	if key.Mods&ModCtrl != 0 {
		b.WriteString("⌃")
	}
	if key.Mods&ModAlt != 0 {
		b.WriteString("⌥")
	}
	if key.Mods&ModShift != 0 {
		b.WriteString("⇧")
	}
	b.WriteString(displayCode(key.Code))
	return b.String()
}

// FormatCommand formats a command's primary shortcut, or "" when it has none.
func (k *Keymap) FormatCommand(command CommandID) string {
	label, _ := k.Shortcut(command)
	return label
}

// Default returns Runa's approved keymap.
func Default() *Keymap { return New(defaultBindings()) }

func defaultBindings() []Binding {
	return []Binding{
		{CmdNewTab, K(ModCmd, "T"), ScopeGlobal, ""},
		{CmdNewWindow, K(ModCmd, "N"), ScopeGlobal, ""},
		{CmdOpenFile, K(ModCmd, "O"), ScopeGlobal, ""},
		{CmdOpenFolder, K(ModCmd|ModAlt, "O"), ScopeGlobal, ""},
		{CmdSave, K(ModCmd, "S"), ScopeGlobal, ""},
		{CmdSaveAs, K(ModCmd|ModShift, "S"), ScopeGlobal, ""},
		{CmdClosePaneOrTab, K(ModCmd, "W"), ScopeGlobal, ""},
		{CmdCloseWindow, K(ModCmd|ModShift, "W"), ScopeGlobal, ""},
		{CmdReopenClosedTab, K(ModCmd|ModShift, "T"), ScopeGlobal, ""},
		{CmdSplitRight, K(ModCmd, "D"), ScopeGlobal, ""},
		{CmdSplitDown, K(ModCmd|ModShift, "D"), ScopeGlobal, ""},
		{CmdSplitDualMode, K(ModCmd|ModAlt, "/"), ScopeGlobal, ""},
		{CmdQuickOpen, K(ModCmd, "P"), ScopeGlobal, ""},
		{CmdQuickOpen, K(ModCmd|ModShift, "O"), ScopeGlobal, ""},
		{CmdJumpHeading, K(ModCmd|ModShift, "J"), ScopeGlobal, ""},
		{CmdCommandPalette, K(ModCmd|ModShift, "P"), ScopeGlobal, ""},
		{CmdGlobalSearch, K(ModCmd|ModShift, "F"), ScopeGlobal, ""},
		{CmdFind, K(ModCmd, "F"), ScopeEditor, ""},
		{CmdFindReplace, K(ModCmd|ModAlt, "F"), ScopeEditor, ""},
		{CmdToggleSidebar, K(ModCmd, "\\"), ScopeGlobal, ""},
		{CmdSidebarFiles, K(ModCmd|ModShift, "1"), ScopeGlobal, ""},
		{CmdSidebarOutline, K(ModCmd|ModShift, "2"), ScopeGlobal, ""},
		{CmdToggleShowIgnored, K(ModCmd|ModShift, "."), ScopeSidebar, ""},
		{CmdToggleSourceMode, K(ModCmd, "/"), ScopeEditor, ""},
		{CmdToggleTypewriter, K(ModCmd|ModAlt, "T"), ScopeEditor, ""},
		{CmdToggleFocusMode, K(ModCmd|ModShift, "M"), ScopeEditor, ""},
		{CmdPreferences, K(ModCmd, ","), ScopeGlobal, ""},
		{CmdZoomIn, K(ModCmd, "="), ScopeGlobal, ""},
		{CmdZoomIn, K(ModCmd, "+"), ScopeGlobal, ""},
		{CmdZoomOut, K(ModCmd, "-"), ScopeGlobal, ""},
		{CmdZoomReset, K(ModCmd, "0"), ScopeGlobal, ""},
		{CmdMoveTabToNewWindow, K(ModCmd|ModAlt, "N"), ScopeWindow, ""},
	}
}

// MenuItem is one menu command or separator.
type MenuItem struct {
	Command   CommandID `json:"command,omitempty"`
	Separator bool      `json:"separator,omitempty"`
}

// MenuDescriptor is a native menu with its items.
type MenuDescriptor struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	TitleZH string     `json:"titleZh"`
	Items   []MenuItem `json:"items"`
}

// Menu returns the macOS menu structure. Menu titles are data for the UI to
// localize; command labels come from the descriptors.
func (k *Keymap) Menu() []MenuDescriptor {
	sep := MenuItem{Separator: true}
	return []MenuDescriptor{
		{ID: "menu.app", Title: "Runa", TitleZH: "Runa", Items: []MenuItem{
			{Command: CmdPreferences},
		}},
		{ID: "menu.file", Title: "File", TitleZH: "文件", Items: []MenuItem{
			{Command: CmdNewTab}, {Command: CmdNewWindow}, {Command: CmdOpenFile}, {Command: CmdOpenFolder},
			sep,
			{Command: CmdSave}, {Command: CmdSaveAs},
			sep,
			{Command: CmdExportHTML}, {Command: CmdExportPDF},
			sep,
			{Command: CmdClosePaneOrTab}, {Command: CmdCloseWindow}, {Command: CmdReopenClosedTab},
		}},
		{ID: "menu.edit", Title: "Edit", TitleZH: "编辑", Items: []MenuItem{
			{Command: CmdFind}, {Command: CmdFindReplace},
		}},
		{ID: "menu.paragraph", Title: "Paragraph", TitleZH: "段落", Items: []MenuItem{
			{Command: CmdJumpHeading},
			sep,
			{Command: CmdToggleTypewriter}, {Command: CmdToggleFocusMode},
		}},
		{ID: "menu.format", Title: "Format", TitleZH: "格式", Items: []MenuItem{
			{Command: CmdToggleSourceMode},
		}},
		{ID: "menu.view", Title: "View", TitleZH: "视图", Items: []MenuItem{
			{Command: CmdToggleSidebar}, {Command: CmdSidebarFiles}, {Command: CmdSidebarOutline},
			sep,
			{Command: CmdSplitRight}, {Command: CmdSplitDown}, {Command: CmdSplitDualMode},
			sep,
			{Command: CmdQuickOpen}, {Command: CmdCommandPalette}, {Command: CmdGlobalSearch},
			sep,
			{Command: CmdZoomIn}, {Command: CmdZoomOut}, {Command: CmdZoomReset},
		}},
		{ID: "menu.window", Title: "Window", TitleZH: "窗口", Items: []MenuItem{
			{Command: CmdMoveTabToNewWindow}, {Command: CmdMergeAllWindows},
		}},
	}
}

// CommandDescriptor is a command's localizable label and search metadata.
type CommandDescriptor struct {
	ID       CommandID `json:"id"`
	Title    string    `json:"title"`
	TitleZH  string    `json:"titleZh"`
	Category string    `json:"category"`
	Keywords []string  `json:"keywords,omitempty"`
	Shortcut string    `json:"shortcut,omitempty"`
	Scope    Scope     `json:"scope"`
}

type commandMeta struct {
	id       CommandID
	en, zh   string
	category string
	keywords []string
}

var commandCatalog = []commandMeta{
	{CmdNewTab, "New Tab", "新建标签页", "File", []string{"tab", "create", "标签"}},
	{CmdNewWindow, "New Window", "新建窗口", "File", []string{"window", "create", "窗口"}},
	{CmdOpenFile, "Open File…", "打开文件…", "File", []string{"open", "document", "打开"}},
	{CmdOpenFolder, "Open Folder…", "打开文件夹…", "File", []string{"workspace", "folder", "文件夹"}},
	{CmdSave, "Save", "保存", "File", []string{"write", "disk", "保存"}},
	{CmdSaveAs, "Save As…", "另存为…", "File", []string{"save", "copy", "另存"}},
	{CmdExportHTML, "Export HTML…", "导出 HTML…", "File", []string{"export", "html", "web", "导出", "网页"}},
	{CmdExportPDF, "Export PDF…", "导出 PDF…", "File", []string{"export", "pdf", "print", "导出", "打印"}},
	{CmdClosePaneOrTab, "Close Pane or Tab", "关闭分屏或标签页", "File", []string{"close", "pane", "tab", "关闭"}},
	{CmdCloseWindow, "Close Window", "关闭窗口", "File", []string{"close", "window", "关闭"}},
	{CmdReopenClosedTab, "Reopen Closed Tab", "恢复关闭的标签页", "File", []string{"reopen", "restore", "恢复"}},
	{CmdSplitRight, "Split Right", "向右分屏", "View", []string{"split", "pane", "分屏"}},
	{CmdSplitDown, "Split Down", "向下分屏", "View", []string{"split", "pane", "分屏"}},
	{CmdSplitDualMode, "Split Source and Preview", "源码与预览分屏", "View", []string{"source", "preview", "dual", "源码"}},
	{CmdQuickOpen, "Quick Open…", "快速打开…", "Navigation", []string{"file", "jump", "打开"}},
	{CmdJumpHeading, "Jump to Heading…", "跳转标题…", "Navigation", []string{"outline", "heading", "标题"}},
	{CmdCommandPalette, "Command Palette…", "命令面板…", "Navigation", []string{"command", "search", "命令"}},
	{CmdGlobalSearch, "Search in Folder…", "文件夹内搜索…", "Navigation", []string{"find", "workspace", "搜索"}},
	{CmdFind, "Find…", "查找…", "Edit", []string{"search", "document", "查找"}},
	{CmdFindReplace, "Find and Replace…", "查找与替换…", "Edit", []string{"replace", "search", "替换"}},
	{CmdToggleSidebar, "Toggle Sidebar", "切换侧边栏", "View", []string{"sidebar", "hide", "侧边栏"}},
	{CmdSidebarFiles, "Files", "文件", "View", []string{"sidebar", "tree", "文件"}},
	{CmdSidebarOutline, "Outline", "大纲", "View", []string{"sidebar", "headings", "大纲"}},
	{CmdToggleShowIgnored, "Show Ignored Files", "显示忽略的文件", "View", []string{"gitignore", "hidden", "忽略"}},
	{CmdToggleSourceMode, "Toggle Source Mode", "切换源码模式", "View", []string{"markdown", "source", "源码"}},
	{CmdToggleTypewriter, "Typewriter Mode", "打字机模式", "View", []string{"writing", "center", "打字机"}},
	{CmdToggleFocusMode, "Focus Mode", "专注模式", "View", []string{"writing", "dim", "专注"}},
	{CmdPreferences, "Preferences…", "偏好设置…", "App", []string{"settings", "options", "设置"}},
	{CmdZoomIn, "Zoom In", "放大", "View", []string{"larger", "font", "放大"}},
	{CmdZoomOut, "Zoom Out", "缩小", "View", []string{"smaller", "font", "缩小"}},
	{CmdZoomReset, "Actual Size", "实际大小", "View", []string{"zoom", "reset", "重置"}},
	{CmdMoveTabToNewWindow, "Move Tab to New Window", "将标签页移到新窗口", "Window", []string{"tear", "tab", "移动"}},
	{CmdMergeAllWindows, "Merge All Windows", "合并所有窗口", "Window", []string{"merge", "window", "合并"}},
}

// Commands returns every registered command in catalog order.
func (k *Keymap) Commands() []CommandDescriptor {
	out := make([]CommandDescriptor, 0, len(commandCatalog))
	for _, meta := range commandCatalog {
		out = append(out, k.descriptor(meta))
	}
	return out
}

// Command returns one command descriptor.
func (k *Keymap) Command(id CommandID) (CommandDescriptor, bool) {
	for _, meta := range commandCatalog {
		if meta.id == id {
			return k.descriptor(meta), true
		}
	}
	return CommandDescriptor{}, false
}

func (k *Keymap) descriptor(meta commandMeta) CommandDescriptor {
	shortcut, scope := k.shortcutAndScope(meta.id)
	return CommandDescriptor{
		ID:       meta.id,
		Title:    meta.en,
		TitleZH:  meta.zh,
		Category: meta.category,
		Keywords: append([]string(nil), meta.keywords...),
		Shortcut: shortcut,
		Scope:    scope,
	}
}

func (k *Keymap) shortcutAndScope(command CommandID) (string, Scope) {
	if k == nil {
		return "", ""
	}
	for _, binding := range k.bindings {
		if binding.Command == command {
			return k.FormatKey(binding.Key), binding.Scope
		}
	}
	return "", ""
}

// Search returns commands matching a fuzzy query. lang selects the displayed
// title ("zh-Hans" uses Chinese, everything else English). An empty query
// returns every command in catalog order.
func (k *Keymap) Search(query, lang string) []CommandDescriptor {
	query = strings.TrimSpace(query)
	useChinese := strings.HasPrefix(strings.ToLower(lang), "zh")
	all := k.Commands()
	if query == "" {
		return all
	}
	type scored struct {
		cmd   CommandDescriptor
		score int
	}
	var matches []scored
	for _, cmd := range all {
		localized := cmd.Title
		if useChinese {
			localized = cmd.TitleZH
		}
		best := 0
		consider := []string{localized, cmd.Title, cmd.TitleZH, string(cmd.ID), cmd.Category}
		consider = append(consider, cmd.Keywords...)
		for _, target := range consider {
			if score, ok := fuzzyScore(query, target); ok && score > best {
				best = score
			}
		}
		if best > 0 {
			matches = append(matches, scored{cmd: cmd, score: best})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		left, right := matches[i].cmd.Title, matches[j].cmd.Title
		if useChinese {
			left, right = matches[i].cmd.TitleZH, matches[j].cmd.TitleZH
		}
		return left < right
	})
	out := make([]CommandDescriptor, 0, len(matches))
	for _, match := range matches {
		out = append(out, match.cmd)
	}
	return out
}

func fuzzyScore(query, target string) (int, bool) {
	q := []rune(strings.ToLower(query))
	t := []rune(strings.ToLower(target))
	if len(q) == 0 {
		return 0, true
	}
	score, ti, last := 0, 0, -2
	for _, qr := range q {
		found := false
		for ; ti < len(t); ti++ {
			if t[ti] != qr {
				continue
			}
			score++
			if ti == last+1 {
				score += 3
			}
			if ti == 0 || unicode.IsSpace(t[ti-1]) || t[ti-1] == '/' || t[ti-1] == '.' || t[ti-1] == '_' {
				score += 5
			}
			last = ti
			ti++
			found = true
			break
		}
		if !found {
			return 0, false
		}
	}
	if strings.HasPrefix(strings.ToLower(target), strings.ToLower(query)) {
		score += 20
	}
	return score, true
}

func sameKey(a, b Key) bool {
	return a.Mods == b.Mods && strings.EqualFold(a.Code, b.Code)
}

func scopesOverlap(a, b Scope) bool {
	return a == b || a == ScopeGlobal || b == ScopeGlobal
}

func displayCode(code string) string {
	if len([]rune(code)) == 1 {
		r := []rune(code)[0]
		if unicode.IsLetter(r) {
			return strings.ToUpper(code)
		}
	}
	return code
}
