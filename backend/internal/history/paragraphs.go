package history

import (
	"regexp"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

var blankLine = regexp.MustCompile(`\r?\n(?:[ \t]*\r?\n)+`)

func splitBody(body string) []string {
	return slices.DeleteFunc(blankLine.Split(body, -1), func(s string) bool { return strings.TrimSpace(s) == "" })
}

// Keep original paragraph text and indices on each side. First strip equal
// edges so inserting a paragraph in a long page does not mark the rest new.
func paragraphs(left, right string) []core.Data {
	before, after := splitBody(left), splitBody(right)
	start := 0
	for start < min(len(before), len(after)) && before[start] == after[start] {
		start++
	}
	before, after = before[start:], after[start:]
	for len(before) > 0 && len(after) > 0 && before[len(before)-1] == after[len(after)-1] {
		before, after = before[:len(before)-1], after[:len(after)-1]
	}
	pickRemoval := chooseEdit(before, after)
	out := []core.Data{}
	for i, j := 0, 0; i < len(before) || j < len(after); {
		switch {
		case i < len(before) && j < len(after) && before[i] == after[j]:
			i++
			j++
		case j == len(after) || i < len(before) && pickRemoval(i, j):
			out = append(out, core.Data{"kind": "remove", "index": start + i, "text": before[i]})
			i++
		default:
			out = append(out, core.Data{"kind": "add", "index": start + j, "text": after[j]})
			j++
		}
	}
	return out
}

// Longest common subsequence for typical edits. Bound auxiliary memory on
// large rewrites by matching the next available occurrence in reading order.
func chooseEdit(a, b []string) func(int, int) bool {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	n := len(b) + 1
	if (len(a)+1)*n > 1<<20 {
		last := map[string]int{}
		for i, s := range b {
			last[s] = i + 1
		}
		return func(i, j int) bool { return last[a[i]] <= j }
	}
	size := make([]int, (len(a)+1)*n)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			k := i*n + j
			if a[i] == b[j] {
				size[k] = 1 + size[k+n+1]
			} else {
				size[k] = max(size[k+n], size[k+1])
			}
		}
	}
	return func(i, j int) bool { return size[(i+1)*n+j] >= size[i*n+j+1] }
}
