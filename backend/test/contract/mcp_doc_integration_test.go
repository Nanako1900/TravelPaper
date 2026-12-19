//go:build integration

package contract_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestMCPDocumentationMatchesDiscoveryAndBatchExample(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	v.edit(t, id, `{"can_create_books":true}`, 1)
	md, err := os.ReadFile("../../../docs/contract/mcp-tools.md")
	testdb.Require(t, err)
	var documented []string
	var section string
	for line := range strings.SplitSeq(string(md), "\n") {
		if title, ok := strings.CutPrefix(line, "## "); ok {
			section = title
		}
		// These two tool families are delivered in B4.
		if section == "读图片" || section == "附件与配图" {
			continue
		}
		if row, ok := strings.CutPrefix(line, "| \x60"); ok {
			name, _, _ := strings.Cut(row, "\x60")
			documented = append(documented, name)
		}
	}
	slices.Sort(documented)
	listed := v.tools(t, true)
	slices.Sort(listed)
	if !slices.Equal(documented, listed) {
		t.Fatalf("documentation lists %v, discovery lists %v", documented, listed)
	}
	_, example, _ := strings.Cut(string(md), "\x60\x60\x60json\n")
	example, _, _ = strings.Cut(example, "\n\x60\x60\x60")
	var args object
	testdb.Require(t, json.Unmarshal([]byte(example), &args))
	wantFields(t, args, object{"book_id": "<book_id>"})
	args["book_id"] = v.book
	result := v.tool(t, "apply_changes", args, "")
	results := rowsOf(t, result, "results", 2)
	wantFields(t, results[0], object{"title": "星原", "version": 1})
	wantFields(t, results[1], object{"city": "雾川", "version": 1})
	group := textField(t, result, "change_set_id")
	wantFields(t, v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body, object{"op_count": 2, "summary": "示例之旅"})
	next := v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "")
	if textField(t, next, "change_set_id") == group {
		t.Fatal("summary left batch open")
	}
}
