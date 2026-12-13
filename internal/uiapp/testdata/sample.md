# Runa 设计原则

纸面是阅读的主场，工具应当退后，让文字自己发光。Runa 用暖纸与墨色建立安静、可信的写作空间。

## 排版与节奏 Typography

行高 1.70 与 720pt 的纸面宽度，让中英文混排都保持呼吸感。**好的默认值** 比一百个开关更重要；行内代码 `runa/spec.md` 与 ==安静的光== 也应当清晰。

### 细节决定质感

> 设计不是装饰，而是秩序。
>
> — 一份关于专注的笔记

- [x] 全高毛玻璃侧栏，发丝线从窗口顶端贯通到底部
- [ ] 双视口实时联动：所见即所得与 Markdown 源码互相投影
- [ ] 360ms RGBA 主题渐变，在中点完成明暗翻转

## 代码与数据

~~~go
func main() {
    app := runa.New("Runa.app")
    app.Open("notes/中文 文档.md")
    app.Run()
}
~~~

| 层级 | 圆角 | 用途 |
| --- | --- | --- |
| Window | 14pt | 窗口 |
| Control | 8pt | 分段控件 |
| Inner | 6pt | 文件树行 / 标签胶囊 |

### 关于专注 Focus

当侧栏收起，页边出现 2px 的目录刻度；写作时只留下文字、光标与一点点安静的光。Runa prefers a calm surface over chrome.

## 尾声

> Write plainly. Read slowly. Keep the paper warm.

任务列表与引用块都应当保持克制、清晰，并且在 Light 与 Dark 下都达到 WCAG AA。
