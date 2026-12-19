package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicProjectionRemovesNestedMetadataWithoutChangingImage(t *testing.T) {
	r := Record{Key: Key{Kind: "item", ID: NewID()}, Data: Data{
		"_private": true, "place": Data{"name": "星原", "_origin": "private"},
		"links": []Data{{"_user_id": NewID(), "title": "雾川"}}}}
	out := r.Public()
	b, err := json.Marshal(out)
	if err != nil || strings.Contains(string(b), `"_`) || !strings.Contains(string(b), "星原") || !strings.Contains(string(b), "雾川") {
		t.Fatalf("invalid public document: %s", b)
	}
	Object(out["place"])["name"] = "团团"
	if !r.Data.Bool("_private") || Object(r.Data["place"]).String("_origin") != "private" || Object(r.Data["place"]).String("name") != "星原" {
		t.Fatal("projection changed the original")
	}
}
