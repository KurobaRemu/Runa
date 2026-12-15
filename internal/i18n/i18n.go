// Package i18n holds Runa's zh-Hans/en UI dictionary and the AST guard that
// rejects hardcoded user-facing strings in UI packages.
package i18n

import (
	"os"
	"strings"
)

// Lang is a UI language selection.
type Lang string

const (
	// LangSystem follows the macOS locale.
	LangSystem Lang = "system"
	// LangZH is Simplified Chinese.
	LangZH Lang = "zh-Hans"
	// LangEN is English.
	LangEN Lang = "en"
)

// Key is a strongly typed dictionary key.
type Key string

// Menus.
const (
	MenuFile      Key = "menu.file"
	MenuEdit      Key = "menu.edit"
	MenuParagraph Key = "menu.paragraph"
	MenuFormat    Key = "menu.format"
	MenuView      Key = "menu.view"
	MenuWindow    Key = "menu.window"
	MenuHelp      Key = "menu.help"
)

// Commands.
const (
	CommandNewTab             Key = "command.new_tab"
	CommandNewWindow          Key = "command.new_window"
	CommandOpenFile           Key = "command.open_file"
	CommandOpenFolder         Key = "command.open_folder"
	CommandSave               Key = "command.save"
	CommandSaveAs             Key = "command.save_as"
	CommandExportHTML         Key = "command.export_html"
	CommandExportPDF          Key = "command.export_pdf"
	CommandClosePaneOrTab     Key = "command.close_pane_or_tab"
	CommandCloseWindow        Key = "command.close_window"
	CommandReopenClosedTab    Key = "command.reopen_closed_tab"
	CommandSplitRight         Key = "command.split_right"
	CommandSplitDown          Key = "command.split_down"
	CommandSplitDualMode      Key = "command.split_dual_mode"
	CommandQuickOpen          Key = "command.quick_open"
	CommandJumpHeading        Key = "command.jump_heading"
	CommandCommandPalette     Key = "command.command_palette"
	CommandGlobalSearch       Key = "command.global_search"
	CommandFind               Key = "command.find"
	CommandFindReplace        Key = "command.find_replace"
	CommandToggleSidebar      Key = "command.toggle_sidebar"
	CommandSidebarFiles       Key = "command.sidebar_files"
	CommandSidebarOutline     Key = "command.sidebar_outline"
	CommandToggleShowIgnored  Key = "command.toggle_show_ignored"
	CommandToggleSourceMode   Key = "command.toggle_source_mode"
	CommandToggleTypewriter   Key = "command.toggle_typewriter"
	CommandToggleFocusMode    Key = "command.toggle_focus_mode"
	CommandPreferences        Key = "command.preferences"
	CommandZoomIn             Key = "command.zoom_in"
	CommandZoomOut            Key = "command.zoom_out"
	CommandZoomReset          Key = "command.zoom_reset"
	CommandMoveTabToNewWindow Key = "command.move_tab_to_new_window"
	CommandMergeAllWindows    Key = "command.merge_all_windows"
)

// Sidebar.
const (
	SidebarFiles            Key = "sidebar.files"
	SidebarOutline          Key = "sidebar.outline"
	SidebarSearch           Key = "sidebar.search"
	SidebarNewFile          Key = "sidebar.new_file"
	SidebarNewFolder        Key = "sidebar.new_folder"
	SidebarRename           Key = "sidebar.rename"
	SidebarDelete           Key = "sidebar.delete"
	SidebarReveal           Key = "sidebar.reveal"
	SidebarCopyRelativePath Key = "sidebar.copy_relative_path"
	SidebarCopyAbsolutePath Key = "sidebar.copy_absolute_path"
	SidebarCopyMarkdownPath Key = "sidebar.copy_markdown_path"
	SidebarRefresh          Key = "sidebar.refresh"
	SidebarShowIgnored      Key = "sidebar.show_ignored"
	SidebarHideIgnored      Key = "sidebar.hide_ignored"
	SidebarEmptyFolder      Key = "sidebar.empty_folder"
	SidebarNoFolder         Key = "sidebar.no_folder"
	SidebarNoHeadings       Key = "sidebar.no_headings"
	SidebarNoHeadingsHint   Key = "sidebar.no_headings_hint"
)

// Palette.
const (
	PaletteQuickOpenPlaceholder    Key = "palette.quick_open_placeholder"
	PaletteCommandPlaceholder      Key = "palette.command_placeholder"
	PaletteHeadingPlaceholder      Key = "palette.heading_placeholder"
	PaletteGlobalSearchPlaceholder Key = "palette.global_search_placeholder"
	PaletteNoResults               Key = "palette.no_results"
	PaletteRecentFiles             Key = "palette.recent_files"
	PaletteCommands                Key = "palette.commands"
	PaletteHeadings                Key = "palette.headings"
	PaletteResultsCount            Key = "palette.results_count"
	PaletteResultSingular          Key = "palette.result_singular"
	PaletteLoading                 Key = "palette.loading"
	PaletteCancelHint              Key = "palette.cancel_hint"
	PaletteNavHint                 Key = "palette.nav_hint"
	PaletteTagFile                 Key = "palette.tag_file"
	PaletteTagRecent               Key = "palette.tag_recent"
	PaletteTagHeading              Key = "palette.tag_heading"
	PaletteTagCommand              Key = "palette.tag_command"
	PaletteTagFilename             Key = "palette.tag_filename"
	PaletteTagBody                 Key = "palette.tag_body"
	PaletteSearchFailed            Key = "palette.search_failed"
)

// Find bar.
const (
	FindNext              Key = "find.next"
	FindPrevious          Key = "find.previous"
	FindClose             Key = "find.close"
	FindToggleReplace     Key = "find.toggle_replace"
	FindCaseSensitive     Key = "find.case_sensitive"
	FindCaseShort         Key = "find.case_short"
	FindWholeWord         Key = "find.whole_word"
	FindWholeShort        Key = "find.whole_short"
	FindRegex             Key = "find.regex"
	FindRegexShort        Key = "find.regex_short"
	FindReplacePlaceholder Key = "find.replace_placeholder"
	FindRegexUnsupported  Key = "find.regex_unsupported"
	FindBadPattern        Key = "find.bad_pattern"
	FindCountZero         Key = "find.count_zero"
	FindCountPending      Key = "find.count_pending"
	FindCountUnknown      Key = "find.count_unknown"
	FindCountCurrent      Key = "find.count_current"
)

// Settings.
const (
	SettingsTitle                Key = "settings.title"
	SettingsGeneral              Key = "settings.general"
	SettingsAppearance           Key = "settings.appearance"
	SettingsTypography           Key = "settings.typography"
	SettingsImagesExport         Key = "settings.images_export"
	SettingsShortcuts            Key = "settings.shortcuts"
	SettingsAppearanceMode       Key = "settings.appearance_mode"
	SettingsAppearanceSystem     Key = "settings.appearance_system"
	SettingsAppearanceLight      Key = "settings.appearance_light"
	SettingsAppearanceDark       Key = "settings.appearance_dark"
	SettingsLightTheme           Key = "settings.light_theme"
	SettingsDarkTheme            Key = "settings.dark_theme"
	SettingsFontPreset           Key = "settings.font_preset"
	SettingsFontSans             Key = "settings.font_sans"
	SettingsFontSerif            Key = "settings.font_serif"
	SettingsFontCustom           Key = "settings.font_custom"
	SettingsCustomFont           Key = "settings.custom_font"
	SettingsCodeFont             Key = "settings.code_font"
	SettingsFontSize             Key = "settings.font_size"
	SettingsLineHeight           Key = "settings.line_height"
	SettingsMaxWidth             Key = "settings.max_width"
	SettingsAutoSave             Key = "settings.auto_save"
	SettingsHotExit              Key = "settings.hot_exit"
	SettingsHideSingleTabBar     Key = "settings.hide_single_tab_bar"
	SettingsVibrancySidebar      Key = "settings.vibrancy_sidebar"
	SettingsTypewriter           Key = "settings.typewriter"
	SettingsFocusMode            Key = "settings.focus_mode"
	SettingsMarginTickRail       Key = "settings.margin_tick_rail"
	SettingsSpellCheck           Key = "settings.spell_check"
	SettingsGrammarCheck         Key = "settings.grammar_check"
	SettingsImagePolicy          Key = "settings.image_policy"
	SettingsImagePolicyAssets    Key = "settings.image_policy_assets"
	SettingsImagePolicyDocAssets Key = "settings.image_policy_doc_assets"
	SettingsImagePolicyKeep      Key = "settings.image_policy_keep"
	SettingsPDFPaper             Key = "settings.pdf_paper"
	SettingsPDFA4                Key = "settings.pdf_a4"
	SettingsPDFLetter            Key = "settings.pdf_letter"
	SettingsPDFMargin            Key = "settings.pdf_margin"
	SettingsPDFMarginNormal      Key = "settings.pdf_margin_normal"
	SettingsPDFMarginNarrow      Key = "settings.pdf_margin_narrow"
	SettingsPDFMarginWide        Key = "settings.pdf_margin_wide"
	SettingsLanguage             Key = "settings.language"
	SettingsLanguageSystem       Key = "settings.language_system"
	SettingsLanguageChinese      Key = "settings.language_chinese"
	SettingsLanguageEnglish      Key = "settings.language_english"
	SettingsRestoreDefaults      Key = "settings.restore_defaults"
	SettingsIncreaseItem         Key = "settings.increase_item"
	SettingsDecreaseItem         Key = "settings.decrease_item"
)

// Spelling and grammar.
const (
	SpellingLearn  Key = "spelling.learn"
	SpellingIgnore Key = "spelling.ignore"
)

// Status and toast messages.
const (
	StatusSaved             Key = "status.saved"
	StatusSaving            Key = "status.saving"
	StatusUnsaved           Key = "status.unsaved"
	StatusDraftRestored     Key = "status.draft_restored"
	StatusDraftSaved        Key = "status.draft_saved"
	StatusExternallyUpdated Key = "status.externally_updated"
	StatusExternallyDeleted Key = "status.externally_deleted"
	StatusCopied            Key = "status.copied"
	StatusRenamed           Key = "status.renamed"
	StatusDeleted           Key = "status.deleted"
	StatusSearching         Key = "status.searching"
	StatusSearchCancelled   Key = "status.search_cancelled"
	StatusNoResults         Key = "status.no_results"
	StatusWordCount         Key = "status.word_count"
	StatusSelectionCount    Key = "status.selection_count"
	StatusLineEnding        Key = "status.line_ending"
	StatusEncoding          Key = "status.encoding"
	StatusRecoveredDraft    Key = "status.recovered_draft"
	StatusWriteFailed       Key = "status.write_failed"
	StatusRenameFailed      Key = "status.rename_failed"
	StatusWordCountZero     Key = "status.word_count_zero"
	StatusImageSaveFailed   Key = "status.image_save_failed"
	StatusExporting         Key = "status.exporting"
	StatusExportSucceeded   Key = "status.export_succeeded"
	StatusExportFailed      Key = "status.export_failed"
	StatusExportBusy        Key = "status.export_busy"
)

// Export dialogs.
const (
	DialogExportHTML Key = "dialog.export_html"
	DialogExportPDF  Key = "dialog.export_pdf"
)

// Word statistics popover.
const (
	StatsTitle       Key = "stats.title"
	StatsCJK         Key = "stats.cjk"
	StatsEnglish     Key = "stats.english"
	StatsCharacters  Key = "stats.characters"
	StatsLines       Key = "stats.lines"
	StatsLineEnding  Key = "stats.line_ending"
	StatsEditSource  Key = "stats.edit_source"
	StatsPreviewMode Key = "stats.preview_mode"
)

// Command-line tool installation.
const (
	InstallCLI             Key = "install.cli"
	InstallSuccessTitle    Key = "install.success_title"
	InstallSuccessBody     Key = "install.success_body"
	InstallPermissionTitle Key = "install.permission_title"
	InstallPermissionBody  Key = "install.permission_body"
	InstallFailedTitle     Key = "install.failed_title"
	InstallFailedBody      Key = "install.failed_body"
)

// Empty state.
const (
	EmptyTitle       Key = "empty.title"
	EmptyPlaceholder Key = "empty.placeholder"
	EmptyRecent      Key = "empty.recent"
	EmptyTour        Key = "empty.tour"
	EmptyOpenFolder  Key = "empty.open_folder"
	EmptyNewFile     Key = "empty.new_file"
)

// Toolbar and dialogs.
const (
	ToolbarSourceMode        Key = "toolbar.source_mode"
	ToolbarSplitView         Key = "toolbar.split_view"
	ToolbarPreview           Key = "toolbar.preview"
	ToolbarToggleSidebar     Key = "toolbar.toggle_sidebar"
	PaneClose                Key = "pane.close"
	DialogCancel             Key = "dialog.cancel"
	DialogOK                 Key = "dialog.ok"
	DialogSave               Key = "dialog.save"
	DialogDontSave           Key = "dialog.dont_save"
	DialogUnsavedTitle       Key = "dialog.unsaved_title"
	DialogUnsavedMessage     Key = "dialog.unsaved_message"
	DialogUnsavedDetail      Key = "dialog.unsaved_detail"
	DialogUnsavedMultiple    Key = "dialog.unsaved_multiple"
	DialogDiscard            Key = "dialog.discard"
	DialogDelete             Key = "dialog.delete"
	DialogRename             Key = "dialog.rename"
	DialogUntitled           Key = "dialog.untitled"
	DialogRecoverDraft       Key = "dialog.recover_draft"
	DialogDiscardDraft       Key = "dialog.discard_draft"
	DialogCloseWithoutSaving Key = "dialog.close_without_saving"
	DialogReplace            Key = "dialog.replace"
	DialogReplaceAll         Key = "dialog.replace_all"
	DialogFindPlaceholder    Key = "dialog.find_placeholder"
)

type entry struct {
	key Key
	en  string
	zh  string
}

// entries is the single source of both dictionaries, so key parity is
// structural rather than maintained by hand.
var entries = []entry{
	{MenuFile, "File", "文件"},
	{MenuEdit, "Edit", "编辑"},
	{MenuParagraph, "Paragraph", "段落"},
	{MenuFormat, "Format", "格式"},
	{MenuView, "View", "视图"},
	{MenuWindow, "Window", "窗口"},
	{MenuHelp, "Help", "帮助"},

	{CommandNewTab, "New Tab", "新建标签页"},
	{CommandNewWindow, "New Window", "新建窗口"},
	{CommandOpenFile, "Open File…", "打开文件…"},
	{CommandOpenFolder, "Open Folder…", "打开文件夹…"},
	{CommandSave, "Save", "保存"},
	{CommandSaveAs, "Save As…", "另存为…"},
	{CommandExportHTML, "Export HTML…", "导出 HTML…"},
	{CommandExportPDF, "Export PDF…", "导出 PDF…"},
	{CommandClosePaneOrTab, "Close Pane or Tab", "关闭分屏或标签页"},
	{CommandCloseWindow, "Close Window", "关闭窗口"},
	{CommandReopenClosedTab, "Reopen Closed Tab", "恢复关闭的标签页"},
	{CommandSplitRight, "Split Right", "向右分屏"},
	{CommandSplitDown, "Split Down", "向下分屏"},
	{CommandSplitDualMode, "Split Source and Preview", "源码与预览分屏"},
	{CommandQuickOpen, "Quick Open…", "快速打开…"},
	{CommandJumpHeading, "Jump to Heading…", "跳转标题…"},
	{CommandCommandPalette, "Command Palette…", "命令面板…"},
	{CommandGlobalSearch, "Search in Folder…", "文件夹内搜索…"},
	{CommandFind, "Find…", "查找…"},
	{CommandFindReplace, "Find and Replace…", "查找与替换…"},
	{CommandToggleSidebar, "Toggle Sidebar", "切换侧边栏"},
	{CommandSidebarFiles, "Files", "文件"},
	{CommandSidebarOutline, "Outline", "大纲"},
	{CommandToggleShowIgnored, "Show Ignored Files", "显示忽略的文件"},
	{CommandToggleSourceMode, "Toggle Source Mode", "切换源码模式"},
	{CommandToggleTypewriter, "Typewriter Mode", "打字机模式"},
	{CommandToggleFocusMode, "Focus Mode", "专注模式"},
	{CommandPreferences, "Preferences…", "偏好设置…"},
	{CommandZoomIn, "Zoom In", "放大"},
	{CommandZoomOut, "Zoom Out", "缩小"},
	{CommandZoomReset, "Actual Size", "实际大小"},
	{CommandMoveTabToNewWindow, "Move Tab to New Window", "将标签页移到新窗口"},
	{CommandMergeAllWindows, "Merge All Windows", "合并所有窗口"},

	{SidebarFiles, "Files", "文件"},
	{SidebarOutline, "Outline", "大纲"},
	{SidebarSearch, "Search", "搜索"},
	{SidebarNewFile, "New File", "新建文件"},
	{SidebarNewFolder, "New Folder", "新建文件夹"},
	{SidebarRename, "Rename", "重命名"},
	{SidebarDelete, "Move to Trash", "移到废纸篓"},
	{SidebarReveal, "Reveal in Finder", "在 Finder 中显示"},
	{SidebarCopyRelativePath, "Copy Relative Path", "复制相对路径"},
	{SidebarCopyAbsolutePath, "Copy Absolute Path", "复制绝对路径"},
	{SidebarCopyMarkdownPath, "Copy Markdown Link", "复制 Markdown 链接"},
	{SidebarRefresh, "Refresh", "刷新"},
	{SidebarShowIgnored, "Show Ignored", "显示已忽略"},
	{SidebarHideIgnored, "Hide Ignored", "隐藏已忽略"},
	{SidebarEmptyFolder, "This folder is empty", "此文件夹为空"},
	{SidebarNoFolder, "No Folder Open", "未打开文件夹"},
	{SidebarNoHeadings, "No Headings", "无标题"},
	{SidebarNoHeadingsHint, "Add # headings to navigate this document.", "添加 # 标题即可在此导航。"},

	{PaletteQuickOpenPlaceholder, "Search files by name", "按名称搜索文件"},
	{PaletteCommandPlaceholder, "Type a command", "输入命令"},
	{PaletteHeadingPlaceholder, "Jump to a heading", "跳转到标题"},
	{PaletteGlobalSearchPlaceholder, "Search in folder", "在文件夹中搜索"},
	{PaletteNoResults, "No results", "无结果"},
	{PaletteRecentFiles, "Recent Files", "最近文件"},
	{PaletteCommands, "Commands", "命令"},
	{PaletteHeadings, "Headings", "标题"},
	{PaletteResultsCount, "%d results", "%d 条结果"},
	{PaletteResultSingular, "1 result", "1 条结果"},
	{PaletteLoading, "Searching…", "正在搜索…"},
	{PaletteCancelHint, "Esc to cancel", "Esc 取消"},
	{PaletteNavHint, "> Commands · @ Headings · ↑↓ Navigate · ↵ Open · Esc Close", "> 命令 · @ 标题 · ↑↓ 导航 · ↵ 打开 · Esc 关闭"},
	{PaletteTagFile, "File", "文件"},
	{PaletteTagRecent, "Recent", "最近"},
	{PaletteTagHeading, "Heading", "标题"},
	{PaletteTagCommand, "Command", "命令"},
	{PaletteTagFilename, "Filename", "文件名"},
	{PaletteTagBody, "Content", "正文"},
	{PaletteSearchFailed, "Search failed", "搜索失败"},

	{FindNext, "Next match", "下一个匹配"},
	{FindPrevious, "Previous match", "上一个匹配"},
	{FindClose, "Close find bar", "关闭查找栏"},
	{FindToggleReplace, "Toggle replace", "切换替换"},
	{FindCaseSensitive, "Match case", "区分大小写"},
	{FindCaseShort, "Aa", "Aa"},
	{FindWholeWord, "Whole word", "全词匹配"},
	{FindWholeShort, "W", "词"},
	{FindRegex, "Regular expression", "正则表达式"},
	{FindRegexShort, ".*", ".*"},
	{FindReplacePlaceholder, "Replace with", "替换为"},
	{FindRegexUnsupported, "Regular expressions are not available in Source Mode", "源码模式不支持正则表达式"},
	{FindBadPattern, "Invalid regular expression", "正则表达式无效"},
	{FindCountZero, "0/0", "0/0"},
	{FindCountPending, "≥%d", "≥%d"},
	{FindCountUnknown, "—/%d", "—/%d"},
	{FindCountCurrent, "%d/%d", "%d/%d"},

	{SettingsTitle, "Settings", "设置"},
	{SettingsGeneral, "General", "通用"},
	{SettingsAppearance, "Appearance", "外观"},
	{SettingsTypography, "Typography & Writing", "排版与写作"},
	{SettingsImagesExport, "Images & Export", "图片与导出"},
	{SettingsShortcuts, "Shortcuts", "快捷键"},
	{SettingsAppearanceMode, "Appearance", "外观"},
	{SettingsAppearanceSystem, "System", "跟随系统"},
	{SettingsAppearanceLight, "Light", "浅色"},
	{SettingsAppearanceDark, "Dark", "深色"},
	{SettingsLightTheme, "Light Theme", "浅色主题"},
	{SettingsDarkTheme, "Dark Theme", "深色主题"},
	{SettingsFontPreset, "Font", "字体"},
	{SettingsFontSans, "Sans Serif", "无衬线"},
	{SettingsFontSerif, "Serif", "衬线"},
	{SettingsFontCustom, "Custom", "自定义"},
	{SettingsCustomFont, "Custom Font Family", "自定义字体"},
	{SettingsCodeFont, "Code Font", "代码字体"},
	{SettingsFontSize, "Font Size", "字号"},
	{SettingsLineHeight, "Line Height", "行高"},
	{SettingsMaxWidth, "Maximum Content Width", "最大内容宽度"},
	{SettingsAutoSave, "Auto Save", "自动保存"},
	{SettingsHotExit, "Hot Exit", "热退出"},
	{SettingsHideSingleTabBar, "Hide Tab Bar for a Single Tab", "单标签时隐藏标签栏"},
	{SettingsVibrancySidebar, "Sidebar Vibrancy", "侧边栏毛玻璃"},
	{SettingsTypewriter, "Typewriter Mode", "打字机模式"},
	{SettingsFocusMode, "Focus Mode", "专注模式"},
	{SettingsMarginTickRail, "Margin Tick Rail", "页边目录刻度轨"},
	{SettingsSpellCheck, "Spell Check", "拼写检查"},
	{SettingsGrammarCheck, "Grammar Check", "语法检查"},
	{SettingsImagePolicy, "Image Save Policy", "图片保存策略"},
	{SettingsImagePolicyAssets, "Copy to ./assets", "复制到 ./assets"},
	{SettingsImagePolicyDocAssets, "Copy to ./${filename}.assets", "复制到 ./${filename}.assets"},
	{SettingsImagePolicyKeep, "Keep Original Path", "保留原路径"},
	{SettingsPDFPaper, "PDF Paper Size", "PDF 纸张大小"},
	{SettingsPDFA4, "A4", "A4"},
	{SettingsPDFLetter, "Letter", "Letter"},
	{SettingsPDFMargin, "PDF Margins", "PDF 页边距"},
	{SettingsPDFMarginNormal, "Normal", "标准"},
	{SettingsPDFMarginNarrow, "Narrow", "窄"},
	{SettingsPDFMarginWide, "Wide", "宽"},
	{SettingsLanguage, "Language", "语言"},
	{SettingsLanguageSystem, "System", "跟随系统"},
	{SettingsLanguageChinese, "简体中文", "简体中文"},
	{SettingsLanguageEnglish, "English", "English"},
	{SettingsRestoreDefaults, "Restore Defaults", "恢复默认"},
	{SettingsIncreaseItem, "Increase %s", "增大%s"},
	{SettingsDecreaseItem, "Decrease %s", "减小%s"},

	{SpellingLearn, "Learn Spelling", "学习拼写"},
	{SpellingIgnore, "Ignore", "忽略"},

	{StatusSaved, "Saved", "已保存"},
	{StatusSaving, "Saving…", "正在保存…"},
	{StatusUnsaved, "Unsaved changes", "未保存的更改"},
	{StatusDraftRestored, "Draft restored", "已恢复草稿"},
	{StatusDraftSaved, "Draft snapshot saved", "草稿快照已保存"},
	{StatusExternallyUpdated, "Updated externally · ⌘Z to undo", "已在外部更新 · ⌘Z 撤销"},
	{StatusExternallyDeleted, "File deleted on disk · ⌘S to recover", "磁盘文件已删除 · ⌘S 恢复"},
	{StatusCopied, "Copied", "已复制"},
	{StatusRenamed, "Renamed", "已重命名"},
	{StatusDeleted, "Moved to Trash", "已移到废纸篓"},
	{StatusSearching, "Searching…", "正在搜索…"},
	{StatusSearchCancelled, "Search cancelled", "搜索已取消"},
	{StatusNoResults, "No results", "无结果"},
	{StatusWordCount, "%d words · %d min", "%d 字 · %d 分钟"},
	{StatusSelectionCount, "%d characters selected", "已选择 %d 个字符"},
	{StatusLineEnding, "Line ending: %s", "换行符：%s"},
	{StatusEncoding, "Encoding: %s", "编码：%s"},
	{StatusRecoveredDraft, "Recovered unsaved changes", "已恢复未保存的更改"},
	{StatusWriteFailed, "Could not save the file", "无法保存文件"},
	{StatusRenameFailed, "Could not rename the file", "无法重命名文件"},
	{StatusWordCountZero, "0 words", "0 字"},
	{StatusImageSaveFailed, "Could not save the image", "无法保存图片"},
	{StatusExporting, "Exporting…", "正在导出…"},
	{StatusExportSucceeded, "Export complete", "导出完成"},
	{StatusExportFailed, "Export failed", "导出失败"},
	{StatusExportBusy, "An export is already running", "已有导出任务正在进行"},
	{DialogExportHTML, "Export HTML", "导出 HTML"},
	{DialogExportPDF, "Export PDF", "导出 PDF"},

	{StatsTitle, "Document Statistics", "文档统计"},
	{StatsCJK, "CJK words", "中文字数"},
	{StatsEnglish, "English words", "英文词数"},
	{StatsCharacters, "Characters", "总字符"},
	{StatsLines, "Lines", "行数"},
	{StatsLineEnding, "Line ending", "换行符"},
	{StatsEditSource, "Edit in Source Mode", "在源码模式中编辑"},
	{StatsPreviewMode, "Return to Preview", "返回预览"},

	{InstallCLI, "Install 'runa' Command…", "安装命令行工具 “runa”…"},
	{InstallSuccessTitle, "Command Line Tool", "命令行工具"},
	{InstallSuccessBody, "Linked /usr/local/bin/runa to %s.", "已将 /usr/local/bin/runa 链接到 %s。"},
	{InstallPermissionTitle, "Could Not Install Command", "无法安装命令行工具"},
	{InstallPermissionBody, "Permission denied. Run this command in Terminal:\n\n%s", "没有权限。请在终端执行：\n\n%s"},
	{InstallFailedTitle, "Could Not Install Command", "无法安装命令行工具"},
	{InstallFailedBody, "Could not create the link:\n\n%s", "无法创建链接：\n\n%s"},

	{EmptyTitle, "Start writing", "开始写作"},
	{EmptyPlaceholder, "Type something…", "输入一些内容…"},
	{EmptyRecent, "Recent Documents", "最近文档"},
	{EmptyTour, "Runa Interaction Guide", "Runa 交互指南"},
	{EmptyOpenFolder, "Open a Folder", "打开文件夹"},
	{EmptyNewFile, "New File", "新建文件"},

	{ToolbarSourceMode, "Source Mode", "源码模式"},
	{ToolbarSplitView, "Split View", "分屏视图"},
	{ToolbarPreview, "Preview", "预览"},
	{ToolbarToggleSidebar, "Toggle Sidebar", "切换侧边栏"},
	{PaneClose, "Close pane", "关闭分屏"},
	{DialogCancel, "Cancel", "取消"},
	{DialogOK, "OK", "确定"},
	{DialogSave, "Save", "保存"},
	{DialogDontSave, "Don't Save", "不保存"},
	{DialogUnsavedTitle, "Unsaved Changes", "未保存的更改"},
	{DialogUnsavedMessage, "Do you want to save the changes made to \"%s\"?", "是否保存对“%s”所做的更改？"},
	{DialogUnsavedDetail, "Your changes will be lost if you don't save them.", "如果不保存，您的更改将会丢失。"},
	{DialogUnsavedMultiple, "%d documents have unsaved changes.", "%d 个文档有未保存的更改。"},
	{DialogDiscard, "Discard", "放弃"},
	{DialogDelete, "Delete", "删除"},
	{DialogRename, "Rename", "重命名"},
	{DialogUntitled, "Untitled", "未命名"},
	{DialogRecoverDraft, "Recover Draft", "恢复草稿"},
	{DialogDiscardDraft, "Discard Draft", "放弃草稿"},
	{DialogCloseWithoutSaving, "Close Without Saving", "不保存并关闭"},
	{DialogReplace, "Replace", "替换"},
	{DialogReplaceAll, "Replace All", "全部替换"},
	{DialogFindPlaceholder, "Find", "查找"},
}

var (
	english  = map[Key]string{}
	chinese  = map[Key]string{}
	keyOrder []Key
)

func init() {
	for _, item := range entries {
		if _, exists := english[item.key]; exists {
			panic("i18n: duplicate key " + string(item.key))
		}
		english[item.key] = item.en
		chinese[item.key] = item.zh
		keyOrder = append(keyOrder, item.key)
	}
}

// Resolve turns a language preference into a concrete dictionary language.
func Resolve(lang Lang) Lang {
	switch lang {
	case LangZH:
		return LangZH
	case LangEN:
		return LangEN
	}
	return systemLang()
}

func systemLang() Lang {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		value := strings.ToLower(os.Getenv(name))
		if value == "" {
			continue
		}
		if strings.Contains(value, "zh") {
			return LangZH
		}
		return LangEN
	}
	return LangEN
}

// T returns the localized message. A missing key falls back to English and
// then to the key itself, so a typo is visible but never empty.
func T(lang Lang, key Key) string {
	if Resolve(lang) == LangZH {
		if text, ok := chinese[key]; ok {
			return text
		}
	}
	if text, ok := english[key]; ok {
		return text
	}
	return string(key)
}

// Has reports whether key exists in both dictionaries.
func Has(key Key) bool {
	_, en := english[key]
	_, zh := chinese[key]
	return en && zh
}

// Keys returns every dictionary key in declaration order.
func Keys() []Key { return append([]Key(nil), keyOrder...) }

// Dictionary returns a copy of one language's messages.
func Dictionary(lang Lang) map[Key]string {
	source := english
	if Resolve(lang) == LangZH {
		source = chinese
	}
	out := make(map[Key]string, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

// MissingKeys lists keys absent from one dictionary. It is always empty in
// the shipped dictionaries; the test keeps it that way.
func MissingKeys(lang Lang) []Key {
	source := english
	if Resolve(lang) == LangZH {
		source = chinese
	}
	var missing []Key
	for _, key := range keyOrder {
		if _, ok := source[key]; !ok {
			missing = append(missing, key)
		}
	}
	return missing
}
