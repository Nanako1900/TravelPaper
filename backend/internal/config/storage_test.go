package config

import (
	"crypto/rand"
	"maps"
	"strings"
	"testing"
)

func TestStorageConfigurationDefaultsAndS3Secrets(t *testing.T) {
	env := validEnv()
	c, err := load(env)
	if err != nil || c.Storage != (Storage{Driver: "local", Dir: ".local/attachments"}) {
		t.Fatal("private default not applied")
	}
	env["ATTACHMENT_STORAGE"] = "local"
	env["ATTACHMENT_DIR"] = "objects"
	c, err = load(env)
	if err != nil || c.Storage != (Storage{Driver: "local", Dir: "objects"}) {
		t.Fatal("custom attachment directory ignored")
	}
	for key, val := range map[string]string{"ATTACHMENT_STORAGE": "unknown", "ATTACHMENT_DIR": " \t"} {
		invalid := maps.Clone(env)
		invalid[key] = val
		if bad, loadErr := load(invalid); loadErr == nil || bad != (Config{}) {
			t.Errorf("accepted %s", key)
		}
	}
	keys := map[string]string{"S3_ENDPOINT": "https://objects.example.invalid", "S3_BUCKET": "tp-test", "S3_REGION": "test-region", "S3_ACCESS_KEY": rand.Text(), "S3_SECRET_KEY": rand.Text()}
	wanted := Storage{Driver: "s3", Endpoint: keys["S3_ENDPOINT"], Bucket: keys["S3_BUCKET"], Region: keys["S3_REGION"], AccessKey: keys["S3_ACCESS_KEY"], SecretKey: keys["S3_SECRET_KEY"]}
	s3 := validEnv()
	s3["ATTACHMENT_STORAGE"] = "s3"
	maps.Copy(s3, keys)
	c, err = load(s3)
	if err != nil || c.Storage != wanted {
		t.Fatal("incomplete S3 configuration")
	}
	reject := func(m map[string]string, field string) {
		t.Helper()
		bad, problem := load(m)
		if problem == nil || bad != (Config{}) {
			t.Fatalf("accepted %s", field)
		}
		for _, v := range keys {
			if strings.Contains(problem.Error(), v) {
				t.Fatal("storage configuration value in startup diagnostic")
			}
		}
	}
	for key, v := range keys {
		local := maps.Clone(env)
		local[key] = v
		reject(local, key)
		invalid := maps.Clone(s3)
		delete(invalid, key)
		reject(invalid, key)
	}
	s3["ATTACHMENT_DIR"] = "objects"
	reject(s3, "ATTACHMENT_DIR")
}

func TestLoadCleanupRequiresOnlyDatabaseAndSameStorageSettings(t *testing.T) {
	env := map[string]string{"DATABASE_URL": validEnv()["DATABASE_URL"], "ATTACHMENT_DIR": "objects", "STATIC_DIR": "dist"}
	get := func(k string) string { return env[k] }
	c, err := LoadCleanup(get)
	if err != nil || c != (Config{DatabaseURL: env["DATABASE_URL"], StaticDir: "dist", Storage: Storage{Driver: "local", Dir: "objects"}}) {
		t.Fatal("cleanup did not load storage without web credentials")
	}
	for _, key := range []string{"DATABASE_URL", "ATTACHMENT_STORAGE"} {
		invalid := maps.Clone(env)
		invalid[key] = "not-configured"
		if cfg, e := LoadCleanup(func(k string) string { return invalid[k] }); e == nil || cfg != (Config{}) {
			t.Errorf("cleanup accepted invalid %s", key)
		}
	}
}
