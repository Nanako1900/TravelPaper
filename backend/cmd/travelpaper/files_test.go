package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func TestLocalAttachmentsNeverOverlapStaticRoot(t *testing.T) {
	home := t.TempDir()
	pub, uploads := filepath.Join(home, "dist"), filepath.Join(home, "objects")
	for _, dir := range []string{pub, uploads, filepath.Join(uploads, "nested")} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"dist", "objects"} {
		if err := os.Symlink(filepath.Join(home, name), filepath.Join(home, "alias-"+name)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(public, private string) (object.Store, error) {
		return fileStore(config.Config{StaticDir: public, Storage: config.Storage{Driver: "local", Dir: private}})
	}
	for _, pair := range [][2]string{{pub, pub}, {pub, filepath.Join(pub, "nested")}, {filepath.Join(uploads, "nested"), uploads}, {filepath.Join(home, "alias-objects"), uploads}, {pub, filepath.Join(home, "alias-dist", "child")}, {pub, filepath.Join(home, "alias-objects")}} {
		if s, err := check(pair[0], pair[1]); s != nil || !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("unprotected directory pair: %v", err)
		}
	}
	if s, err := check(filepath.Join(home, "missing"), uploads); s != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("unresolvable root accepted")
	}
	s, err := check(pub, uploads)
	if err != nil {
		t.Fatal(err)
	}
	key := core.NewID()
	if err = s.Put(t.Context(), key, []byte{1}); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(uploads)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if data, readErr := root.ReadFile(key); readErr != nil || !bytes.Equal(data, []byte{1}) {
		t.Fatal("object stored outside configured directory")
	}
}

func TestProcessStorageUsesConfiguredS3EndpointAndRedactsBothKeys(t *testing.T) {
	key, access, secret := core.NewID(), rand.Text(), rand.Text()
	seen := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/tp-files/"+key || !strings.Contains(r.Header.Get("Authorization"), "Credential="+access+"/") || !strings.Contains(r.Header.Get("Authorization"), "/test-region/s3/") {
			t.Error("wrong S3 request")
		}
		seen <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	env := map[string]string{"DATABASE_URL": "postgres://localhost/travelpaper", "ATTACHMENT_STORAGE": "s3", "S3_ENDPOINT": srv.URL, "S3_REGION": "test-region", "S3_BUCKET": "tp-files", "S3_ACCESS_KEY": access, "S3_SECRET_KEY": secret}
	get := func(k string) string { return env[k] }
	cfg, err := config.LoadCleanup(get)
	if err != nil {
		t.Fatal(err)
	}
	s, err := fileStore(cfg)
	if err != nil || s.Delete(t.Context(), key) != nil || len(seen) != 1 {
		t.Fatal("S3 storage not used")
	}
	var log bytes.Buffer
	processLogger(&log, slog.LevelInfo, get).Error("test", "db_message", access+" "+secret)
	if strings.Contains(log.String(), access) || strings.Contains(log.String(), secret) || strings.Count(log.String(), "[redacted]") != 2 {
		t.Fatal("storage credentials not redacted")
	}
	env["S3_ENDPOINT"] = "http://example.invalid"
	log.Reset()
	if code := run(t.Context(), []string{"cleanup"}, get, &log); code != 1 || !strings.Contains(log.String(), "configure object storage") || strings.Contains(log.String(), access) || strings.Contains(log.String(), secret) || strings.Contains(log.String(), env["S3_ENDPOINT"]) {
		t.Fatal("invalid endpoint not rejected safely")
	}
}

type jobProbe struct {
	object.Registry
	object.Store
	t     *testing.T
	key   string
	calls []string
	fail  string
}

func (p *jobProbe) purge(context.Context) (int64, error) {
	p.calls = append(p.calls, "purge")
	if p.fail == "purge" {
		return 0, fs.ErrInvalid
	}
	return 3, nil
}
func (p *jobProbe) Delete(_ context.Context, key string) error {
	if key != p.key {
		p.t.Fatal("wrong object deleted")
	}
	p.calls = append(p.calls, "delete")
	if p.fail == "delete" {
		return fs.ErrPermission
	}
	return nil
}
func (p *jobProbe) Sweep(ctx context.Context, now time.Time, remove func(context.Context, string) error) (int64, error) {
	if now.Location() != time.UTC || time.Since(now).Abs() > time.Minute {
		p.t.Fatal("wrong sweep time")
	}
	p.calls = append(p.calls, "sweep")
	return 1, remove(ctx, p.key)
}

func TestMaintenanceCommitsPurgeBeforeReclaimAndReportsErrors(t *testing.T) {
	for _, failure := range []string{"purge", "delete", ""} {
		probe := &jobProbe{t: t, key: core.NewID(), fail: failure}
		var log bytes.Buffer
		job := maintenanceJob{purge: probe.purge, registry: probe, files: probe, logger: diagnostic.New(&log, slog.LevelInfo, "", "")}
		n, err := job.run(t.Context())
		calls := strings.Join(probe.calls, " ")
		if failure == "purge" {
			if !errors.Is(err, fs.ErrInvalid) || calls != "purge" || n != 0 || log.Len() != 0 {
				t.Fatal("tried to reclaim after failed transaction")
			}
			continue
		}
		if n != 3 || calls != "purge sweep delete" {
			t.Fatalf("rows=%d, calls=%s", n, calls)
		}
		if failure == "delete" {
			if !errors.Is(err, fs.ErrPermission) || log.Len() != 0 {
				t.Fatal("hid storage failure")
			}
			diagnostic.Failure(job.logger, "expire data", err)
			if !strings.Contains(log.String(), "reclaim unused files") || !strings.Contains(log.String(), `"module":"attachments"`) ||
				!strings.Contains(log.String(), `"reason":"permission denied"`) || strings.Contains(log.String(), probe.key) {
				t.Fatal("cleanup diagnostics")
			}
			t.Log(log.String())
			continue
		}
		if err != nil || !strings.Contains(log.String(), `"rows":3,"objects":1`) || strings.Contains(log.String(), probe.key) {
			t.Fatal("inaccurate cleanup counts")
		}
	}
}

func TestCleanupRejectsExtraArgumentsAndReportsFailedPurge(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://127.0.0.1:1/travelpaper", "ATTACHMENT_DIR": filepath.Join(t.TempDir(), "objects")}
	get := func(k string) string { return env[k] }
	var out bytes.Buffer
	if run(t.Context(), []string{"cleanup", "up"}, get, &out) != 2 || !strings.Contains(out.String(), "seed|cleanup") {
		t.Fatal("unexpected command accepted")
	}
	out.Reset()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if code := run(ctx, []string{"cleanup"}, get, &out); code != 1 || !strings.Contains(out.String(), "purge expired data") || !strings.Contains(out.String(), "begin cleanup") {
		t.Fatalf("exit=%d log=%s", code, &out)
	}
}

func TestAlbumCleanupIndependentFromAttachmentReclamation(t *testing.T) {
	for _, failure := range []string{"purge", "delete", ""} {
		probe := &jobProbe{t: t, key: core.NewID(), fail: failure}
		albumErr := errors.New("album cleanup")
		job := maintenanceJob{purge: probe.purge, registry: probe, files: probe, album: func(context.Context) error {
			probe.calls = append(probe.calls, "album")
			return albumErr
		}}
		_, err := job.run(t.Context())
		if !errors.Is(err, albumErr) || probe.calls[len(probe.calls)-1] != "album" ||
			failure == "delete" && !errors.Is(err, fs.ErrPermission) || failure == "purge" && !errors.Is(err, fs.ErrInvalid) {
			t.Fatal("maintenance did not attempt both cleanup paths or lost an error")
		}
	}
}
