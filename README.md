# Runa

Native desktop WYSIWYG Markdown editor written in Go, powered by [KurobaRemu/mygo](https://github.com/KurobaRemu/mygo) (`feel/seed8`).

原生桌面所见即所得（WYSIWYG）Markdown 编辑器，基于 Go 与 [KurobaRemu/mygo](https://github.com/KurobaRemu/mygo) 构建。

## Features

- **Source-preserving WYSIWYG editing**: Inline marker reveal (`Marker Reveal`), structural editing for headings, lists, blockquotes, links, and code blocks, with byte-preserving Markdown save (`ui/richtext`).
- **Source Code Mode**: Toggle seamlessly between WYSIWYG and plain Markdown source mode via `Cmd+/` (`Ctrl+/` on non-macOS).
- **Native desktop shell**: Native menu bar (`File`, `Edit`, `Format`, `View`, `Window`), Open / Save / Save As dialogs, unsaved-change close prompt, and macOS file-open / Finder launch support.
- **Built-in macOS latency & startup benchmarks**: Optional `--bench` (`type,scroll,ime,reveal`) and `--startup-probe` flags in [`bench_darwin.go`](./bench_darwin.go).

## Build & Test

Requires Go `1.27+`.

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build -o runa .
```

Open a Markdown file:

```sh
./runa path/to/file.md
```

## Shortcuts

| Action | macOS | Windows / Linux |
| --- | --- | --- |
| Open | `Cmd+O` | `Ctrl+O` |
| Save | `Cmd+S` | `Ctrl+S` |
| Save As | `Cmd+Shift+S` | `Ctrl+Shift+S` |
| Undo / Redo | `Cmd+Z` / `Cmd+Shift+Z` | `Ctrl+Z` / `Ctrl+Shift+Z` |
| Bold / Italic / Hyperlink | `Cmd+B` / `Cmd+I` / `Cmd+K` | `Ctrl+B` / `Ctrl+I` / `Ctrl+K` |
| Toggle Source Code Mode | `Cmd+/` | `Ctrl+/` |

## Dependencies

This module consumes the customized WYSIWYG rich-text & Markdown kernel in [`github.com/KurobaRemu/mygo`](https://github.com/KurobaRemu/mygo) via `replace` in [`go.mod`](./go.mod).

## License

MIT — see [LICENSE](./LICENSE).
