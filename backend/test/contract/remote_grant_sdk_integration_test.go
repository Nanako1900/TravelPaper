//go:build integration

package contract_test

import (
	"net/http"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Pause the final download after authorization. Change the grant and the
// target independently so even a conflict must observe the current grant.
func TestB7SDKRemoteGrantChangeDuringDownload(t *testing.T) {
	for mode, want := range map[string]string{"write": "version_conflict", "disconnected": "unauthenticated", "read": "forbidden"} {
		t.Run(mode, func(t *testing.T) {
			v := visit(t)
			id := textField(t, v.grant(t), "id")
			item := v.tool(t, "add_item", object{"book_id": v.book, "date": planDate, "type": "sight", "title": "雾川"}, "")
			itemID := textField(t, item, "id")
			fetching, release := make(chan struct{}, 1), make(chan struct{})
			photo := b4PNG(t)
			v.files.ServeExamplePhotos(t, func(w http.ResponseWriter, r *http.Request) {
				select {
				case fetching <- struct{}{}:
				default:
					t.Error("duplicate request")
				}
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", photo.media)
				_, _ = w.Write(photo.file)
			})
			patch := planOp("update_item", object{"item_id": itemID, "version": 1, "highlight": true})
			args := object{"book_id": v.book, "ops": []any{patch, linkedPhoto("item", itemID, "photo")}}
			done := make(chan *sdk.CallToolResult, 1)
			go func() {
				result, err := v.client.CallTool(t.Context(), &sdk.CallToolParams{Name: "apply_changes", Arguments: args})
				if err != nil {
					t.Errorf("tool call failed (%T)", err)
				}
				done <- result
			}()
			func() {
				defer close(release)
				select {
				case <-fetching:
				case <-time.After(5 * time.Second):
					t.Fatal("missing request")
				}
				switch mode {
				case "disconnected":
					v.call(t, v.owner, "deleteAIConnection", id, "", 204, "If-Match", `"1"`)
				case "read":
					v.edit(t, id, `{"access":"read"}`, 1)
				}
				v.call(t, v.peer, "patchItem", v.book+"/"+itemID, `{"title":"团团"}`, 200, "If-Match", `"1"`)
			}()
			data := toolData(t, "apply_changes", <-done, want)
			details := obj(t, obj(t, data["error"])["details"])
			if mode == "write" {
				wantFields(t, details, object{"op_index": 0})
				wantFields(t, obj(t, details["current"]), object{"title": "团团", "version": 2, "highlight": false})
			} else if len(details) != 0 {
				t.Fatal("returned book data after losing authorization")
			}
			current := v.call(t, v.peer, "getItem", v.book+"/"+itemID, "", 200)
			wantFields(t, current.body, object{"version": 2, "highlight": false, "cover_photo_id": nil})
			b4Objects(t, v.site, 0)
			t.Logf("grant=%s error=%s current=%t no photo or edit committed", mode, want, details["current"] != nil)
			v.cleanLogs(t)
		})
	}
}
