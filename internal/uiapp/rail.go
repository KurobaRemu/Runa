package uiapp
import (
	"strings"
	"github.com/egoist/mygo/ui/richtext"
)
const railTickHeight float32 = 2
type railTick struct { y, width float32; active bool }
func railWidth(level int) float32 {
	if level == 1 { return 18 }
	if level == 2 { return 12 }
	return 8
}
func railTicks(headings []richtext.HeadingItem, source string, height float32, active int) []railTick {
	if len(headings) == 0 || height <= 0 { return nil }
	total := strings.Count(strings.ReplaceAll(source, "\r\n", "\n"), "\n") + 1
	if total < 2 { total = 2 }
	pad := min(float32(20), max((height-railTickHeight)/2, 0))
	inner := max(height-2*pad-railTickHeight, 0)
	out := make([]railTick, 0, len(headings))
	for i, heading := range headings {
		line := strings.Count(source[:min(max(heading.SourceStart, 0), len(source))], "\n")
		y := pad + float32(line)/float32(total-1)*inner
		out = append(out, railTick{min(max(y, 0), max(height-2, 0)), railWidth(heading.Level), i == active})
	}
	return out
}
func activeHeading(headings []richtext.HeadingItem, source string, offset int) int {
	if len(headings) == 0 { return -1 }
	line := strings.Count(source[:min(max(offset, 0), len(source))], "\n")
	active := 0
	for i, heading := range headings {
		if strings.Count(source[:min(max(heading.SourceStart, 0), len(source))], "\n") > line { break }
		active = i
	}
	return active
}
func railVisible(sidebar bool, headings int) bool { return !sidebar && headings >= 2 }
