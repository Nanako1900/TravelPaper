package feedback

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/media"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/jackc/pgx/v5"
)

//go:generate python3 ../../scripts/feedback-catalog.py

// ImageLimit is independent of attachment storage.
const ImageLimit = 10 << 20
const siteLimit = 2 << 30

var (
	payloadFields  = []string{"category", "text", "page_type", "module", "point", "platform", "client_version", "build", "os_version", "theme", "font_size", "online", "recent_error"}
	keyPattern     = regexp.MustCompile(`^fb1\.([1-9][0-9]{9})\.[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	commitPattern  = regexp.MustCompile(`^[0-9a-f]{12}$`)
	appPattern     = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){2}$`)
	osPattern      = regexp.MustCompile(`^(unknown|(ios|android|macos|windows|linux) [0-9]{1,3}(\.[0-9]{1,3}){0,2})$`)
	requestPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Submission contains only the multipart fields plus the authenticated context.
type Submission struct {
	User, Platform, Key, MIME string
	Payload                   core.Data
	Screenshot                []byte
	HasPattern                func(string) bool
}

func validLocation(d core.Data) bool {
	page := d.String("page_type")
	if d["module"] == nil {
		if d["point"] != nil {
			return false
		}
		if page == "other" || page == "feedback" {
			return true
		}
		for _, p := range modules {
			if page == p {
				return true
			}
		}
		return false
	}
	if page == "" || modules[d.String("module")] != page {
		return false
	}
	point := core.Object(d["point"])
	return d["point"] == nil || fields.Exact(point, "x", "y") && fields.Integer(point["x"], 0, 1000) && fields.Integer(point["y"], 0, 1000)
}

func validError(hint core.Data, registered func(string) bool) bool {
	if !fields.Exact(hint, "code", "path_template", "request_id") {
		return false
	}
	if hint["request_id"] != nil && !requestPattern.MatchString(hint.String("request_id")) {
		return false
	}
	path := hint.String("path_template")
	relative, ok := strings.CutPrefix(path, "/api/v1/")
	if !ok || strings.HasPrefix(relative, "public/") || strings.HasPrefix(relative, "feedback-queue") ||
		slices.Contains([]string{"error-reports", "healthz", "readyz"}, relative) || !registered(path) {
		return false
	}
	switch hint.String("code") {
	case "internal", "unavailable", "http_5xx", "invalid_request", "client_decode_failed":
		return true
	case "client_timeout", "client_network":
		return hint["request_id"] == nil
	}
	return false
}

func (in Submission) validate() error {
	d := in.Payload
	if !fields.Exact(d, payloadFields...) {
		return core.Invalid("payload")
	}
	if !fields.Text(d["text"], 2000) {
		return core.Invalid("text")
	}
	if !slices.Contains([]string{"bug", "usability", "feature"}, d.String("category")) {
		return core.Invalid("category")
	}
	if !validLocation(d) {
		return core.Invalid("module")
	}
	client := d.String("client_version")
	if d.String("platform") != in.Platform || in.Platform == "web" && (d["build"] != nil || client != "unknown" && !commitPattern.MatchString(client)) ||
		in.Platform == "ios" && (d["build"] != nil && !fields.Integer(d["build"], 1, math.MaxInt32) || client != "unknown" && !appPattern.MatchString(client)) {
		return core.Invalid("platform", "client_version", "build")
	}
	_, online := d["online"].(bool)
	if !online || !osPattern.MatchString(d.String("os_version")) ||
		!slices.Contains([]string{"light", "dark"}, d.String("theme")) ||
		!slices.Contains([]string{"small", "normal", "large", "accessibility"}, d.String("font_size")) {
		return core.Invalid("payload")
	}
	if d["recent_error"] != nil && !validError(core.Object(d["recent_error"]), in.HasPattern) {
		return core.Invalid("recent_error")
	}
	return nil
}

func (in Submission) image(ctx context.Context) (object.File, error) {
	if in.Screenshot == nil {
		return object.File{}, nil
	}
	if len(in.Screenshot) > ImageLimit {
		return object.File{}, core.ErrTooLarge
	}
	switch in.MIME {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return object.File{}, core.Invalid("screenshot")
	}
	if http.DetectContentType(in.Screenshot) != in.MIME {
		return object.File{}, core.Invalid("screenshot")
	}
	file, err := media.Process(ctx, in.Screenshot, in.MIME, false)
	if errors.Is(err, media.ErrTooLarge) || len(file.Content) > ImageLimit {
		return object.File{}, core.ErrTooLarge
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return object.File{}, err
	}
	if err != nil {
		return object.File{}, core.Invalid("screenshot")
	}
	return file, nil
}

type proof struct {
	key, request [32]byte
	sent         time.Time
}

func (in Submission) proof() (proof, error) {
	parts := keyPattern.FindStringSubmatch(in.Key)
	if parts == nil {
		return proof{}, core.Invalid("Idempotency-Key")
	}
	unix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return proof{}, core.Invalid("Idempotency-Key")
	}
	payload, err := json.Marshal(in.Payload)
	if err != nil {
		return proof{}, err
	}
	imageHash := sha256.Sum256(in.Screenshot)
	return proof{key: sha256.Sum256([]byte(in.User + "\x00" + in.Key)), sent: time.Unix(unix, 0),
		request: sha256.Sum256(append(payload, imageHash[:]...))}, nil
}

const retryWindow = 90 * 24 * time.Hour

func (tx transaction) replay(ctx context.Context, p proof) (core.Data, error) {
	if p.sent.After(tx.now.Add(5 * time.Minute)) {
		return nil, core.Invalid("Idempotency-Key")
	}
	if !p.sent.Add(retryWindow).After(tx.now) {
		return nil, core.Rule("feedback_key_expired")
	}
	var hash []byte
	var id *string
	var at *time.Time
	err := tx.QueryRow(ctx, `SELECT k.request_hash,f.id::text,f.created_at FROM tp_feedback_keys k
 LEFT JOIN tp_feedback f ON f.id=k.feedback_id AND `+deadline+`>$2 WHERE k.key_hash=$1`, p.key[:], tx.now).Scan(&hash, &id, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if id == nil {
		return nil, &core.Error{Code: "feedback_gone"}
	}
	if !bytes.Equal(hash, p.request[:]) {
		return nil, core.Rule("idempotency_key_reused")
	}
	return core.Data{"id": *id, "created_at": at.UTC()}, nil
}

type rateLimit struct {
	problem *core.Error
	delay   int
}

func (e rateLimit) Error() string      { return "rate limited" }
func (e rateLimit) Unwrap() error      { return e.problem }
func (e rateLimit) RetryAfter() string { return strconv.Itoa(e.delay) }

func (tx transaction) quota(ctx context.Context, user string, size int) error {
	var times []time.Time
	err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT accepted_at FROM tp_feedback_rate
 WHERE user_id=$1 AND accepted_at>$2 ORDER BY accepted_at DESC LIMIT 20)`, user, tx.now.Add(-24*time.Hour)).Scan(&times)
	if err != nil {
		return err
	}
	var wait time.Duration
	if len(times) >= 5 {
		wait = times[4].Add(time.Hour).Sub(tx.now)
	}
	if len(times) >= 20 {
		wait = max(wait, times[19].Add(24*time.Hour).Sub(tx.now))
	}
	if wait > 0 {
		return rateLimit{&core.Error{Code: core.RateLimited}, int(math.Ceil(wait.Seconds()))}
	}
	if size == 0 {
		return nil
	}
	var used int64
	if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(octet_length(content)),0) FROM tp_feedback_images`).Scan(&used); err != nil {
		return err
	}
	return checkImageQuota(used, int64(size))
}

func checkImageQuota(used, size int64) error {
	if size > siteLimit-used {
		return core.Rule("feedback_screenshot_quota_exceeded")
	}
	return nil
}

// Submit stores the receipt, count and re-encoded image atomically.
func (s Service) Submit(ctx context.Context, in Submission) (core.Data, error) {
	p, err := in.proof()
	if err != nil {
		return nil, err
	}
	if err = in.validate(); err != nil {
		return nil, err
	}
	file, err := in.image(ctx)
	if err != nil {
		return nil, err
	}
	var out core.Data
	err = s.run(ctx, true, func(tx transaction) error {
		replay, checkErr := tx.replay(ctx, p)
		if checkErr != nil || replay != nil {
			out = replay
			return checkErr
		}
		if checkErr = tx.quota(ctx, in.User, len(file.Content)); checkErr != nil {
			return checkErr
		}
		id := core.NewID()
		out = core.Data{"id": id, "created_at": tx.now}
		return tx.insert(ctx, id, in, p, file)
	})
	return out, err
}

func (tx transaction) insert(ctx context.Context, id string, in Submission, p proof, file object.File) error {
	_, err := tx.Exec(ctx, `INSERT INTO tp_feedback(id,user_id,created_at,status_at,updated_at,status,payload)
 VALUES($1,$2,$3,$3,$3,'received',$4)`, id, in.User, tx.now, in.Payload)
	if err != nil {
		return err
	}
	if len(file.Content) != 0 {
		if _, err = tx.Exec(ctx, `INSERT INTO tp_feedback_images(feedback_id,mime,content) VALUES($1,$2,$3)`, id, file.MIME, file.Content); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO tp_feedback_keys(key_hash,feedback_id,request_hash,expires_at)
 VALUES ($1,$2,$3,$4)`, p.key[:], id, p.request[:], p.sent.Add(retryWindow)); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO tp_feedback_rate(user_id,accepted_at) VALUES ($1,$2)`, in.User, tx.now); err != nil {
		return err
	}
	return tx.record(ctx, &entry{id: id, status: "received"}, event{actor: "submitter", kind: "submit"})
}
