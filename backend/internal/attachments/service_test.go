package attachments

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/fetch"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type repository struct {
	f                           *testkit.Fixture
	events                      []string
	reserved                    map[string]string
	data                        map[string][]byte
	logs                        bytes.Buffer
	stageErr, putErr, finishErr error
	getErr                      error
	afterPut, afterGet          func()
}

func fakeService() (*Service, *repository) {
	r := &repository{f: fixture(), reserved: map[string]string{}, data: map[string][]byte{}}
	s := New(r.f.Engine, r, diagnostic.New(&r.logs, 0, "", ""))
	s.registry = r
	return s, r
}

func (r *repository) Stage(_ context.Context, book, key, digest string, at time.Time) error {
	r.events = append(r.events, "stage")
	if !core.ValidID(key) || book != r.f.BookID || len(digest) != 64 || at.IsZero() || r.reserved[key] != "" {
		return fs.ErrInvalid
	}
	if r.stageErr != nil {
		return r.stageErr
	}
	r.reserved[key] = digest
	return nil
}

func (r *repository) Put(ctx context.Context, key string, data []byte) error {
	r.events = append(r.events, "put")
	if until, ok := ctx.Deadline(); !ok || time.Until(until) > 30*time.Second {
		return fs.ErrInvalid
	}
	if _, err := object.Unpack(data, r.reserved[key]); err != nil {
		return err
	}
	r.data[key] = slices.Clone(data)
	if r.afterPut != nil {
		r.afterPut()
	}
	return r.putErr
}

func (r *repository) Get(_ context.Context, key string) ([]byte, error) {
	r.events = append(r.events, "get")
	if r.getErr != nil {
		return nil, r.getErr
	}
	raw, ok := r.data[key]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if r.afterGet != nil {
		r.afterGet()
	}
	return slices.Clone(raw), nil
}

func (r *repository) Delete(_ context.Context, key string) error {
	r.events = append(r.events, "delete")
	delete(r.data, key)
	return nil
}

func (r *repository) Finish(ctx context.Context, key string, remove func(context.Context, string) error) error {
	r.events = append(r.events, "finish")
	if until, ok := ctx.Deadline(); !ok || ctx.Err() != nil || time.Until(until) > 30*time.Second || r.reserved[key] == "" {
		return fs.ErrInvalid
	}
	if r.finishErr != nil {
		return r.finishErr
	}
	delete(r.reserved, key)
	for _, row := range r.f.Image.Records {
		if row.Data.String("_object") == key {
			return nil
		}
	}
	for _, g := range r.f.Image.Groups {
		for _, op := range g.Pending {
			if op.After.Data.String("_object") == key {
				return nil
			}
		}
	}
	return remove(ctx, key)
}

func (r *repository) Sweep(context.Context, time.Time, func(context.Context, string) error) (int64, error) {
	return 0, fs.ErrInvalid
}

func picture(t *testing.T) Upload {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 4))); err != nil {
		t.Fatal(err)
	}
	return Upload{Filename: "雾川.png", Declared: "image/png", Data: append(b.Bytes(), []byte("metadata")...), TakenAt: "2026-12-01T10:00:00Z"}
}

func reader(in Upload) func() (Upload, error) { return func() (Upload, error) { return in, nil } }

func mcpWriter(f *testkit.Fixture) changes.Request {
	q := f.Request()
	q.Actor.Via = core.MCP
	q.Actor.AIConnectionID = core.NewID()
	q.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, ClientName: "mock", Write: true}
	return q
}

func TestUploadDedupRetryAndReleaseVerifyOnlyStoredRepresentations(t *testing.T) {
	s, r := fakeService()
	q := r.f.Request()
	q.IdempotencyKey = core.NewID()
	in := picture(t)
	first, err := s.Upload(t.Context(), q, false, reader(in))
	if err != nil || first.Status != 201 || len(r.data) != 1 || len(r.reserved) != 0 || !slices.Equal(r.events, []string{"stage", "put", "finish"}) {
		t.Fatal(first, err, r.events)
	}
	info := core.Object(first.Body)
	id := info.String("id")
	if !core.ValidID(id) || info["filename"] != in.Filename || info["taken_at"] != in.TakenAt || info["mime"] != "image/png" || info["role"] != "inbox" {
		t.Fatal(info)
	}
	repeated, err := s.Upload(t.Context(), q, false, reader(in))
	if err != nil || first.GroupID != repeated.GroupID || core.Object(repeated.Body).String("id") != id || len(r.events) != 3 {
		t.Fatal("non-idempotent upload", err)
	}
	in.Filename = "星原.png"
	second, err := s.Upload(t.Context(), r.f.Request(), false, reader(in))
	if err != nil || core.Object(second.Body).String("id") == id || len(r.data) != 1 || len(r.reserved) != 0 || !slices.Equal(r.events[3:], []string{"get"}) {
		t.Fatal("duplicate storage", err, r.events)
	}
	got, file, err := s.Load(t.Context(), q.Actor, q.BookID, id)
	size, _ := core.Int64(got["size"])
	if err != nil || !reflect.DeepEqual(got, info) || file.MIME != "image/png" || int64(len(file.Content)) != size || bytes.Contains(file.Content, []byte("metadata")) || len(file.Pages) != 1 || len(file.Thumb) == 0 {
		t.Fatal("bad verified response", err)
	}
}

func TestCheckWriterBeforeReadingAndRecheckAfterPut(t *testing.T) {
	s, r := fakeService()
	noRead := func() (Upload, error) { t.Fatal("read untrusted bytes before gate"); return Upload{}, nil }
	for _, tc := range []struct {
		fault string
		want  core.Code
	}{
		{"membership", core.NotFound}, {"scope", core.NotFound}, {"read_only", core.Forbidden}, {"archived", core.BookArchived}, {"anonymous", core.Unauthenticated},
	} {
		q := mcpWriter(r.f)
		book := r.f.Image.Records[core.Key{Kind: "book", ID: r.f.BookID}]
		switch tc.fault {
		case "membership":
			q.Actor.UserID = core.NewID()
		case "scope":
			q.Actor.Connection.BookIDs = nil
		case "read_only":
			q.Actor.Connection.Write = false
		case "archived":
			book.Data["archived"] = true
		case "anonymous":
			q.Actor = core.Actor{}
		}
		_, err := s.Upload(t.Context(), q, false, noRead)
		fail(t, err, &core.Error{Code: tc.want})
		book.Data["archived"] = false
	}
	if cap(s.uploads) != 3 {
		t.Fatal("expected three upload slots")
	}
	for range cap(s.uploads) {
		s.uploads <- struct{}{}
	}
	_, err := s.Upload(t.Context(), r.f.Request(), false, noRead)
	fail(t, err, &core.Error{Code: core.RateLimited})
	for range cap(s.uploads) {
		<-s.uploads
	}
	_, err = s.Upload(t.Context(), r.f.Request(), false, func() (Upload, error) { return Upload{}, core.Invalid("body") })
	fail(t, err, core.Invalid("body"))
	if len(r.events) != 0 || len(s.uploads) != 0 {
		t.Fatal(r.events)
	}
	r.afterPut = func() { delete(r.f.Image.Records, core.Key{Kind: "member", ID: r.f.Actor.MemberID}) }
	_, err = s.Upload(t.Context(), r.f.Request(), false, reader(picture(t)))
	fail(t, err, missing())
	if len(r.f.Image.Groups) != 0 || len(r.data) != 0 || !slices.Equal(r.events, []string{"stage", "put", "finish", "delete"}) {
		t.Fatal(r.events)
	}
}

func TestStagePutAndCommitFailuresReleaseOnlyOwnedReservations(t *testing.T) {
	for _, failed := range []string{"stage", "put", "commit", "disconnect"} {
		s, r := fakeService()
		ctx, cancel := context.WithCancel(t.Context())
		sequence := []string{"stage", "put", "finish", "delete"}
		cause := fs.ErrPermission
		switch failed {
		case "stage":
			r.stageErr = cause
			sequence = sequence[:1]
		case "put":
			r.putErr = cause
		case "commit":
			r.afterPut = func() { r.f.Failure = cause }
		case "disconnect":
			cause = context.Canceled
			r.afterPut = cancel
		}
		_, err := s.Upload(ctx, r.f.Request(), false, reader(picture(t)))
		cancel()
		if !errors.Is(err, cause) || !slices.Equal(r.events, sequence) || len(r.data) != 0 || len(r.reserved) != 0 || len(r.f.Image.Groups) != 0 {
			t.Fatalf("%s %v %v", failed, err, r.events)
		}
	}
}

func TestReleaseFailureLeavesCommittedUploadAndLogsOnlySteps(t *testing.T) {
	s, r := fakeService()
	r.finishErr = &fs.PathError{Op: "finish", Path: "雾川.png", Err: fs.ErrInvalid}
	res, err := s.Upload(t.Context(), r.f.Request(), false, reader(picture(t)))
	if err != nil || res.Status != 201 || len(r.data) != 1 || len(r.f.Image.Groups) != 1 {
		t.Fatal(res, err)
	}
	log := r.logs.String()
	if !strings.Contains(log, `"module":"attachments"`) || !strings.Contains(log, `"step":"release upload"`) || strings.Contains(log, "雾川") || strings.Contains(log, res.GroupID) {
		t.Fatal(log)
	}
	t.Log(log)
}

func TestRemoteSourceRequiresMCPAndAuthorizedTargetBeforeNetwork(t *testing.T) {
	s, r := fakeService()
	q := mcpWriter(r.f)
	in := picture(t)
	original := in.Data
	in.Remote = credit().String("source_url")
	in.Data = nil
	s.remote = func(context.Context, string) ([]byte, string, error) {
		t.Fatal("unexpected fetch")
		return nil, "", nil
	}
	for _, tc := range []struct {
		fault string
		want  error
	}{
		{"web", core.Invalid("source_url")}, {"both", core.Invalid("source_url")}, {"invalid target", missing()}, {"no source", core.Invalid("photo")}, {"missing target", core.Invalid("target")}, {"different credit", core.Invalid("source_url")}, {"extra credit", core.Invalid("photo")}, {"name", core.Invalid("filename")}, {"taken", core.Invalid("taken_at")},
		{"remote own", core.Invalid("source_url")},
	} {
		src, req, photo := in, q, false
		switch tc.fault {
		case "web":
			req = r.f.Request()
		case "both":
			src.Data = original
		case "remote own":
			photo = true
			src.Photo = credit()
			src.Photo["origin"] = "own"
			src.Target = target("book", q.BookID)
		case "invalid target":
			src.Target = target("item", core.NewID())
		case "no source":
			photo = true
			src.Target = target("book", q.BookID)
		case "missing target":
			photo = true
			src.Photo = credit()
			src.Data, src.Remote = original, ""
		case "different credit":
			photo = true
			src.Photo = credit()
			src.Target = target("book", q.BookID)
			src.Remote += "/2"
		case "extra credit":
			src.Photo = credit()
		case "name":
			src.Filename = "."
		case "taken":
			src.TakenAt = "2026-12-01"
		}
		_, err := s.Upload(t.Context(), req, photo, reader(src))
		fail(t, err, tc.want)
	}
	if len(r.events) != 0 {
		t.Fatal("unexpected storage calls")
	}
}

func TestRemoteAndCallerDeclarationsMustBothMatchContent(t *testing.T) {
	s, r := fakeService()
	q := mcpWriter(r.f)
	in := picture(t)
	original := in.Data
	in.Remote = credit().String("source_url")
	in.Data = nil
	for _, tc := range []struct {
		http, mcp string
		err, want error
	}{
		{"image/jpeg", "image/png", nil, core.Invalid("mime")},
		{"image/png", "image/jpeg", nil, core.Invalid("mime")},
		{"image/png", "image/png", fetch.ErrTooLarge, core.ErrTooLarge},
		{"", "image/png", core.Invalid("source_url"), core.Invalid("source_url")},
	} {
		s.remote = func(context.Context, string) ([]byte, string, error) { return original, tc.http, tc.err }
		in.Declared = tc.mcp
		_, err := s.Upload(t.Context(), q, false, reader(in))
		if errors.Is(tc.want, core.ErrTooLarge) {
			if !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
		} else {
			fail(t, err, tc.want)
		}
	}
	_, err := s.Upload(t.Context(), q, false, reader(Upload{Filename: "星原", Data: make([]byte, object.MaxFileBytes+1)}))
	if !errors.Is(err, core.ErrTooLarge) || len(r.events) != 0 {
		t.Fatal(err, r.events)
	}
	for _, typ := range []string{"image/png", "", "application/octet-stream"} {
		s.remote = func(_ context.Context, raw string) ([]byte, string, error) {
			if raw != in.Remote {
				t.Fatalf("wrong URL")
			}
			return original, typ, nil
		}
		in.Photo, in.Target = credit(), target("day", firstDay)
		res, err := s.Upload(t.Context(), q, true, reader(in))
		d := core.Object(res.Body)
		if err != nil || res.Status != 201 || d["role"] != "photo" || !reflect.DeepEqual(core.Object(d["photo"]), in.Photo) || !reflect.DeepEqual(core.Object(d["target"]), in.Target) {
			t.Fatal(err, d)
		}
	}
}

func TestLoadChecksPrivacyAndVerifiesKeyDigestTypeAndSize(t *testing.T) {
	s, r := fakeService()
	other := peer(r.f)
	q := r.f.Request()
	res, uploadErr := s.Upload(t.Context(), q, false, reader(picture(t)))
	if uploadErr != nil {
		t.Fatal(uploadErr)
	}
	id := core.Object(res.Body).String("id")
	key := core.Key{Kind: "attachment", ID: id}
	row := r.f.Image.Records[key]
	for _, actor := range []core.Actor{other.Actor, {Via: core.Web, UserID: core.NewID()}, {}} {
		got, file, err := s.Load(t.Context(), actor, q.BookID, id)
		code := core.NotFound
		if actor.UserID == "" {
			code = core.Unauthenticated
		}
		fail(t, err, &core.Error{Code: code})
		if got != nil || !reflect.DeepEqual(file, object.File{}) || slices.Contains(r.events, "get") {
			t.Fatal("storage contacted or metadata leaked")
		}
	}
	for name, val := range map[string]any{"_object": "..", "_digest": strings.Repeat("f", 64), "size": 1, "mime": "image/jpeg"} {
		bad := core.Clone(row)
		bad.Data[name] = val
		r.f.Image.Records[key] = bad
		r.events = nil
		got, file, err := s.Load(t.Context(), q.Actor, q.BookID, id)
		if !errors.Is(err, fs.ErrInvalid) || got != nil || !reflect.DeepEqual(file, object.File{}) || name == "_object" && len(r.events) != 0 {
			t.Fatal(name, err)
		}
	}
	r.f.Image.Records[key] = row
	delete(r.data, row.Data.String("_object"))
	got, file, err := s.Load(t.Context(), q.Actor, q.BookID, id)
	if !errors.Is(err, fs.ErrNotExist) || got != nil || !reflect.DeepEqual(file, object.File{}) {
		t.Fatal(err)
	}
}

func TestHeldUploadKeepsObjectPrivateUntilConfirmed(t *testing.T) {
	s, r := fakeService()
	q := mcpWriter(r.f)
	q.Actor.Connection.HoldChanges = true
	in := picture(t)
	res, err := s.Upload(t.Context(), q, false, reader(in))
	if err != nil || res.Status != 202 || !core.ValidID(res.GroupID) || len(r.data) != 1 {
		t.Fatal(err, res)
	}
	pending := r.f.Image.Groups[res.GroupID].Pending[0].After
	_, _, err = s.Load(t.Context(), q.Actor, q.BookID, pending.ID)
	fail(t, err, missing())
	apply(t, r.f, r.f.Request(), changes.Command{Name: "confirmChangeSet", Target: res.GroupID})
	d, file, err := s.Load(t.Context(), q.Actor, q.BookID, pending.ID)
	if err != nil || d["id"] != pending.ID || file.MIME != "image/png" || len(file.Pages) != 1 {
		t.Fatal(err, d)
	}
}

func TestArchivePermitsKeyedReplayWithoutAccessToStorage(t *testing.T) {
	s, r := fakeService()
	req := r.f.Request()
	req.IdempotencyKey = "camera"
	in := picture(t)
	first, err := s.Upload(t.Context(), req, false, reader(in))
	if err != nil || first.Status != 201 {
		t.Fatal(err, first)
	}
	r.f.Image.Records[core.Key{Kind: "book", ID: r.f.BookID}].Data["archived"] = true
	r.events = nil
	r.stageErr, r.getErr = fs.ErrPermission, fs.ErrPermission
	got, err := s.Upload(t.Context(), req, false, reader(in))
	if err != nil || got.GroupID != first.GroupID || got.Status != 201 || core.Object(got.Body).String("id") != core.Object(first.Body).String("id") {
		t.Fatal("replay failed", err)
	}
	req.IdempotencyKey = "different"
	_, err = s.Upload(t.Context(), req, false, reader(in))
	fail(t, err, &core.Error{Code: core.BookArchived})
	req.IdempotencyKey = ""
	_, err = s.Upload(t.Context(), req, false, func() (Upload, error) { t.Fatal("read archived book body"); return Upload{}, nil })
	fail(t, err, &core.Error{Code: core.BookArchived})
	req.IdempotencyKey = "camera"
	delete(r.f.Image.Records, core.Key{Kind: "member", ID: req.Actor.MemberID})
	_, err = s.Upload(t.Context(), req, false, func() (Upload, error) { t.Fatal("read after membership ended"); return Upload{}, nil })
	fail(t, err, missing())
	if len(r.events) != 0 || len(r.f.Image.Groups) != 1 {
		t.Fatal("storage or change group touched during replay", r.events)
	}
}

func TestKeyedBearerKeepsWriteAndRemoteArchiveChecks(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	req.IdempotencyKey = "camera"
	r.f.Image.Records[core.Key{Kind: "book", ID: r.f.BookID}].Data["archived"] = true
	req.Actor.Connection.Write = false
	_, err := s.Upload(t.Context(), req, false, func() (Upload, error) { t.Fatal("read from read-only connection"); return Upload{}, nil })
	fail(t, err, &core.Error{Code: core.Forbidden})
	req.Actor.Connection.Write = true
	in := picture(t)
	in.Remote, in.Data = credit().String("source_url"), nil
	s.remote = func(context.Context, string) ([]byte, string, error) {
		t.Fatal("fetched on an archived book")
		return nil, "", nil
	}
	_, err = s.Upload(t.Context(), req, false, reader(in))
	fail(t, err, &core.Error{Code: core.BookArchived})
	if len(r.events) != 0 {
		t.Fatal(r.events)
	}
}

func TestDuplicateRechecksReferenceAndMembershipAfterReading(t *testing.T) {
	for _, lost := range []string{"reference", "membership"} {
		s, r := fakeService()
		req := r.f.Request()
		in := picture(t)
		orig, err := s.Upload(t.Context(), req, false, reader(in))
		if err != nil {
			t.Fatal(err)
		}
		key := core.Key{Kind: "attachment", ID: core.Object(orig.Body).String("id")}
		old := r.f.Image.Records[key].Data.String("_object")
		r.events = nil
		r.afterGet = func() {
			if lost == "membership" {
				delete(r.f.Image.Records, core.Key{Kind: "member", ID: req.Actor.MemberID})
				return
			}
			delete(r.f.Image.Records, key)
			delete(r.data, old)
		}
		next, err := s.Upload(t.Context(), req, false, reader(in))
		if lost == "membership" {
			fail(t, err, missing())
			if len(r.f.Image.Groups) != 1 || !slices.Equal(r.events, []string{"get"}) {
				t.Fatal("permission loss wrote a file", r.events)
			}
			continue
		}
		key.ID = core.Object(next.Body).String("id")
		now := r.f.Image.Records[key].Data.String("_object")
		if err != nil || next.Status != 201 || now == old || len(r.data[now]) == 0 || !slices.Equal(r.events, []string{"get", "stage", "put", "finish"}) {
			t.Fatal("adopted lost reference", err, r.events)
		}
	}
}

func TestDuplicateSkipsOnlyDamagedObjectsAndLogsWithoutKeys(t *testing.T) {
	for _, fault := range []error{fs.ErrNotExist, fs.ErrInvalid, io.ErrUnexpectedEOF, fs.ErrPermission} {
		s, r := fakeService()
		req := r.f.Request()
		in := picture(t)
		orig, err := s.Upload(t.Context(), req, false, reader(in))
		if err != nil {
			t.Fatal(err)
		}
		id := core.Object(orig.Body).String("id")
		old := r.f.Image.Records[core.Key{Kind: "attachment", ID: id}].Data.String("_object")
		r.events = nil
		r.getErr = &fs.PathError{Op: "read", Path: old, Err: fault}
		next, err := s.Upload(t.Context(), req, false, reader(in))
		if errors.Is(fault, fs.ErrPermission) {
			if !errors.Is(err, fs.ErrPermission) || len(r.f.Image.Groups) != 1 || !slices.Equal(r.events, []string{"get"}) {
				t.Fatal(err, r.events)
			}
			continue
		}
		log := r.logs.String()
		if err != nil || next.Status != 201 || !slices.Equal(r.events, []string{"get", "stage", "put", "finish"}) || len(r.data) != 2 {
			t.Fatal("did not preserve healthy copy", fault, err, r.events)
		}
		if !strings.Contains(log, `"step":"verify duplicate"`) || strings.Contains(log, old) || strings.Contains(log, id) || strings.Contains(log, in.Filename) {
			t.Fatal("unexpected duplicate log")
		}
	}
}

// The source API is in memory. The fetch package separately exercises the
// production DNS, TLS and transfer checks against its own test servers.
func TestPhotoSourceAPIProducesSameSanitizedObjectForDirectAndBatchUploads(t *testing.T) {
	raw := picture(t).Data
	hits := 0
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.Host != "example.invalid" || r.URL.Path != "/image" {
			t.Fatal("unexpected source request")
		}
		hits++
		w.Header().Set("Content-Type", "image/png")
		if _, err := w.Write(raw); err != nil {
			t.Fatal(err)
		}
	})
	var direct []byte
	for _, batch := range []bool{false, true} {
		s, r := fakeService()
		s.remote = func(ctx context.Context, address string) ([]byte, string, error) {
			w := httptest.NewRecorder()
			api.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, address, nil))
			return w.Body.Bytes(), w.Header().Get("Content-Type"), nil
		}
		req := mcpWriter(r.f)
		in := remotePhoto(t, target("book", req.BookID))
		var result changes.Result
		var err error
		if batch {
			result, err = s.ApplyWithPhotos(t.Context(), req, []changes.Command{{Name: "addPhoto"}}, "", map[int]Upload{0: in})
		} else {
			result, err = s.Upload(t.Context(), req, true, reader(in))
		}
		if err != nil || len(r.data) != 1 || len(r.f.Image.Groups) != 1 {
			t.Fatal("did not commit exactly one photo", err)
		}
		row := r.f.Image.Groups[result.GroupID].Ops[0].After
		data := r.data[row.Data.String("_object")]
		if len(data) == 0 || bytes.Contains(data, []byte("metadata")) || core.Object(row.Data["photo"]).String("source_url") != in.Remote {
			t.Fatal("missing source or unsanitized photo")
		}
		if batch && !bytes.Equal(direct, data) {
			t.Fatal("batch changed the stored image representation")
		}
		direct = data
	}
	if hits != 2 {
		t.Fatal("unexpected retry of remote API")
	}
}
