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
	checkPeriodAliases(t, string(md))
	var documented []string
	for line := range strings.SplitSeq(string(md), "\n") {
		if row, ok := strings.CutPrefix(line, "| \x60"); ok {
			name, _, _ := strings.Cut(row, "\x60")
			documented = append(documented, name)
		}
	}
	slices.Sort(documented)
	listed := v.tools(t, true)
	slices.Sort(listed)
	if len(listed) != 48 || !slices.Equal(documented, listed) {
		t.Fatalf("documentation lists %v, discovery lists %v", documented, listed)
	}
	_, example, _ := strings.Cut(string(md), "\x60\x60\x60json\n")
	example, _, _ = strings.Cut(example, "\n\x60\x60\x60")
	var args object
	testdb.Require(t, json.Unmarshal([]byte(example), &args))
	wantFields(t, args, object{"book_id": "<book_id>"})
	args["book_id"] = v.book
	result := v.tool(t, "apply_changes", args, "")
	results := rowsOf(t, result, "results", 4)
	wantFields(t, results[0], object{"city": "雾川", "title": "示例之旅", "version": 1})
	wantFields(t, results[1], object{"title": "小禾", "type": "food", "version": 1})
	wantFields(t, obj(t, results[1]["place"]), object{"name": "小禾", "address": "雾川 1 号"})
	wantFields(t, obj(t, results[2]["place"]), object{"name": "星原", "address": "雾川 2 号"})
	wantFields(t, results[2], object{"title": "星原", "type": "sight", "highlight": true, "version": 1})
	wantFields(t, results[3], object{"mode": "walk", "from_item_id": results[1]["id"], "to_item_id": results[2]["id"], "minutes": 20})
	group := textField(t, result, "change_set_id")
	wantFields(t, v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body, object{"op_count": 4, "summary": "示例之旅"})
	next := v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "")
	if textField(t, next, "change_set_id") == group {
		t.Fatal("summary left batch open")
	}
}
