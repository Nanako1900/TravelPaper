package contract_test

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

func TestNativeAuthMatchesEveryBrowserSessionAlternative(t *testing.T) {
	d := load(t)
	components := obj(t, d.root["components"])
	schemes := obj(t, components["securitySchemes"])
	app := obj(t, schemes["AppSession"])
	if app["type"] != "http" || app["scheme"] != "bearer" || app["bearerFormat"] != "tpapp" {
		t.Fatal("App sessions need their own HTTP bearer scheme")
	}
	check := func(id string, raw any) {
		t.Helper()
		policy, ok := raw.([]any)
		if !ok {
			t.Fatalf("%s needs an explicit security policy", id)
		}
		web, apps := 0, 0
		for _, rule := range policy {
			alt := obj(t, rule)
			if alt["Session"] != nil {
				web++
			}
			if alt["AppSession"] != nil {
				apps++
				if !reflect.DeepEqual(alt, object{"AppSession": []any{}}) {
					t.Errorf("%s requires extra credentials for App users", id)
				}
			}
		}
		if id == "listOwnerFeedback" || id == "getOwnerFeedback" || id == "patchOwnerFeedback" || id == "deleteOwnerFeedback" || id == "feedbackScreenshot" {
			if web != 1 || apps != 0 || len(policy) != 1 {
				t.Errorf("%s requires browser owner only", id)
			}
			return
		}
		if web != apps || apps > 1 {
			t.Errorf("%s session alternatives web=%d app=%d", id, web, apps)
		}
	}
	check("default", d.root["security"])
	for _, value := range obj(t, d.root["paths"]) {
		for method, raw := range obj(t, value) {
			if method == "parameters" {
				continue
			}
			op := obj(t, raw)
			id, _ := op["operationId"].(string)
			check(id, op["security"])
		}
	}
}

func TestNativeSchemaConstrainsExchangeAndHidesCredentials(t *testing.T) {
	d := load(t)
	request := d.validator(t, schemas+"AppExchangeInput")
	valid := object{"client": "ios", "code": strings.Repeat("A", 43), "code_verifier": strings.Repeat("~_a-", 32), "device_name": strings.Repeat("旅", 64)}
	if err := request.Validate(valid); err != nil {
		t.Fatal("valid exchange example rejected")
	}
	for key := range valid {
		sample := maps.Clone(valid)
		delete(sample, key)
		if request.Validate(sample) == nil {
			t.Errorf("%s is optional", key)
		}
	}
	for name, values := range map[string][]string{
		"client": {"unknown"}, "code": {strings.Repeat("A", 42) + "B", strings.Repeat("a", 43) + "="},
		"code_verifier": {strings.Repeat("-", 42), strings.Repeat("-", 129), strings.Repeat("a", 42) + "="},
		"device_name":   {"", "\u3000", "置\n换", "a\u202eb", strings.Repeat("旅", 65)},
		"redirect_uri":  {"org.example.app:/login/callback"},
	} {
		for _, v := range values {
			sample := maps.Clone(valid)
			sample[name] = v
			if request.Validate(sample) == nil {
				t.Errorf("accepted invalid %s", name)
			}
		}
	}
	list := d.validator(t, schemas+"AppSessionInfo")
	examples := obj(t, obj(t, d.root["components"])["examples"])
	value := obj(t, obj(t, examples["AppSessionList"])["value"])
	items, ok := value["items"].([]any)
	if !ok || len(items) == 0 {
		t.Fatal("missing session list example")
	}
	row := obj(t, items[0])
	if err := list.Validate(row); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"token", "token_hash", "source_code_hash", "user_id", "csrf_token"} {
		sample := maps.Clone(row)
		sample[key] = "sample"
		if list.Validate(sample) == nil {
			t.Errorf("session metadata accepts %s", key)
		}
	}
}
