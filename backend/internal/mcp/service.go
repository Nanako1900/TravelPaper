package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/fetch"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const outputLimit = 1 << 20

// PostWriteTimeout covers reading the request, processing uploads, releasing
// staging reservations and returning the result over Streamable HTTP.
const PostWriteTimeout = 4 * time.Minute

const heldInstruction = "Tell the user to review this change set on the TravelPaper website. It has not taken effect."

type authContext struct{}
type request struct {
	uploadDeadline time.Time
	actor          core.Actor
	log            *slog.Logger
	access         *Access
	calls          atomic.Int64
}

// The transport sets no-cache just before starting each SSE event stream.
// Preserve no-transform and prevent intermediaries from storing the data.
type privateStream struct {
	http.ResponseWriter
	started bool
}

func (s *privateStream) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *privateStream) WriteHeader(status int) {
	if !s.started {
		s.started = true
		s.Header().Set("Cache-Control", "no-store, no-transform")
	}
	s.ResponseWriter.WriteHeader(status)
}

func (s *privateStream) start() {
	if !s.started {
		s.WriteHeader(http.StatusOK)
	}
}

func (s *privateStream) Write(p []byte) (int, error) {
	s.start()
	return s.ResponseWriter.Write(p)
}

func (s *privateStream) FlushError() error {
	s.start()
	return http.NewResponseController(s.ResponseWriter).Flush()
}

// Build each SDK inventory on first use within this handler. The caller's
// identity and permissions belong to the current request, never the cache.
func serverForGrant(build func(bool) *sdk.Server) func(*http.Request) *sdk.Server {
	regular := sync.OnceValue(func() *sdk.Server { return build(false) })
	creator := sync.OnceValue(func() *sdk.Server { return build(true) })
	return func(r *http.Request) *sdk.Server {
		req, _ := r.Context().Value(authContext{}).(*request)
		if req != nil && req.actor.Connection != nil && req.actor.Connection.Write && req.actor.Connection.CanCreateBooks {
			return creator()
		}
		return regular()
	}
}

// Handler authenticates each stateless HTTP POST and checks current capabilities.
func Handler(engine *changes.Engine, access *Access, origin string, files attachments.Transfer) http.Handler {
	selectServer := serverForGrant(func(canCreate bool) *sdk.Server {
		return service(engine, files, canCreate)
	})
	stream := boundedRequests(sdk.NewStreamableHTTPHandler(selectServer, &sdk.StreamableHTTPOptions{
		Stateless: true, MaxRequestBodyBytes: UploadBodyLimit, PropagateRequestCancellation: true,
		Logger: slog.New(slog.DiscardHandler),
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadline := time.Now().Add(PostWriteTimeout - 30*time.Second)
		if origins := r.Header.Values("Origin"); len(origins) > 0 && (len(origins) != 1 || origins[0] != origin || origins[0] == "") {
			server.WriteError(w, r, &core.Error{Code: core.Forbidden})
			return
		}
		actor, err := access.Authenticate(r)
		if err != nil {
			p, ok := errors.AsType[*core.Error](err)
			if ok && p.Code == core.Unauthenticated {
				challenge := `Bearer resource_metadata="` + origin + `/.well-known/oauth-protected-resource/mcp", scope="mcp"`
				if len(r.Header.Values("Authorization")) > 0 {
					challenge += `, error="invalid_token"`
				}
				w.Header().Set("WWW-Authenticate", challenge)
			}
			if ok && p.Code == core.RateLimited {
				w.Header().Set("Retry-After", "60")
			}
			server.WriteError(w, r, diagnostic.At("mcp", "authenticate request", err))
			return
		}
		state := &request{actor: actor, access: access, log: server.Logger(r), uploadDeadline: deadline}
		ctx, release := attachments.WithFileResponse(r.Context())
		defer release()
		stream.ServeHTTP(&privateStream{ResponseWriter: w}, r.WithContext(context.WithValue(ctx, authContext{}, state)))
	})
}

func service(e *changes.Engine, files attachments.Transfer, canCreate bool) *sdk.Server {
	impl := &sdk.Implementation{Name: "TravelPaper", Version: "1.0.0"}
	// SDK diagnostics may contain arbitrary arguments or request headers.
	// Only our allowlisted diagnostics use the request logger.
	s := sdk.NewServer(impl, &sdk.ServerOptions{Instructions: instructions, Logger: slog.New(slog.DiscardHandler)})
	addPlanPrompt(s)
	for _, tool := range catalog.Tools(canCreate) {
		info := &sdk.Tool{Name: tool.Name, Description: tool.Description, InputSchema: tool.Input, Annotations: &sdk.ToolAnnotations{
			ReadOnlyHint: tool.ReadOnly, DestructiveHint: new(tool.Destructive),
			OpenWorldHint: new(catalog.IsUpload(tool.Name) || tool.Name == "apply_changes"),
		}}
		s.AddTool(info, func(ctx context.Context, call *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			req, _ := ctx.Value(authContext{}).(*request)
			if req == nil {
				return failure(nil, &core.Error{Code: core.Unauthenticated}), nil
			}
			args := core.Data{}
			if raw := call.Params.Arguments; len(raw) != 0 {
				var err error
				args, err = fields.DecodeObject(raw)
				if err != nil {
					return failure(req.log, err), nil
				}
			}
			// Limit the work, not the SDK's reply. All calls in one request
			// share the same deadline, including the time spent on its body.
			if catalog.IsUpload(tool.Name) || tool.Name == "apply_changes" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, req.uploadDeadline)
				defer cancel()
			}
			result, err := catalog.Call(ctx, e, files, req.actor, tool.Name, args)
			if err != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					err = errors.Join(server.ErrUnavailable, err)
				}
				return toolFailure(req.log, tool.Name, diagnostic.At("mcp", "call "+tool.Name, err)), nil
			}
			reply := success(req.log, result.Result)
			if !reply.IsError {
				for _, page := range result.Pages {
					reply.Content = append(reply.Content, &sdk.ImageContent{MIMEType: "image/jpeg", Data: page})
				}
			}
			return reply, nil
		})
	}
	s.AddReceivingMiddleware(intercept)
	return s
}

// Reject human-only names without exposing them as available tools.
// Old clients may batch several calls into one POST. Charge the rest here.
func intercept(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (result sdk.Result, err error) {
		state, _ := ctx.Value(authContext{}).(*request)
		if method != "tools/call" || state == nil {
			return next(ctx, method, req)
		}
		defer func() {
			if value := recover(); value != nil {
				state.log.Error("tool panic", "panic_type", fmt.Sprintf("%T", value), "stack", string(debug.Stack()))
				result, err = message(core.Data{"error": core.Data{"code": core.Internal, "message": "internal error", "details": core.Data{}}}, true), nil
			}
		}()
		if state.calls.Add(1) > 1 && !state.access.allow(state.actor.AIConnectionID) {
			return failure(state.log, &core.Error{Code: core.RateLimited}), nil
		}
		if params, ok := req.GetParams().(*sdk.CallToolParamsRaw); ok && params != nil {
			if catalog.HumanOnly(params.Name) {
				return failure(state.log, &core.Error{Code: core.HumanOnly}), nil
			}
			c := state.actor.Connection
			if params.Name == "create_book" && (!c.CanCreateBooks || !c.Write) {
				return failure(state.log, &core.Error{Code: core.Forbidden}), nil
			}
		}
		return next(ctx, method, req)
	}
}

func failure(log *slog.Logger, err error) *sdk.CallToolResult {
	return toolFailure(log, "", err)
}

func toolFailure(log *slog.Logger, name string, err error) *sdk.CallToolResult {
	status, problem := server.PublicError(err)
	details := core.Object(problem["details"])
	// A standalone upload also uses a one-command preflight internally.
	// Only clients that supplied an ops array should see an index.
	if name == "apply_changes" {
		if op, ok := errors.AsType[*changes.OperationError](err); ok {
			details["op_index"] = op.Index
		}
	}
	if status == http.StatusBadRequest {
		if fields, ok := details["fields"].([]string); ok && len(fields) == 1 && fields[0] == "source_url" {
			details["reason"] = "source_url_not_allowed"
			if errors.Is(err, fetch.ErrFailed) {
				details["reason"], details["hint"] = "source_fetch_failed", "try data_base64"
			}
		}
	}
	if status >= 500 && log != nil {
		diagnostic.Failure(log, "handle tool", err)
	}
	return message(core.Data{"error": problem}, true)
}

func success(log *slog.Logger, r changes.Result) *sdk.CallToolResult {
	data := maps.Clone(core.Object(r.Body))
	if data == nil {
		data = core.Data{}
		if r.Body != nil {
			data["result"] = r.Body
		}
	}
	if r.GroupID != "" {
		data["change_set_id"] = r.GroupID
	}
	if r.Status == http.StatusAccepted || r.GroupID != "" && data.String("status") == "held" {
		data["instruction"] = heldInstruction
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return failure(log, diagnostic.At("mcp", "encode result", err))
	}
	if len(raw) > outputLimit {
		if r.GroupID != "" {
			summary := core.Data{"change_set_id": r.GroupID, "truncated": true}
			for _, key := range []string{"id", "version", "status", "instruction"} {
				if v, ok := data[key]; ok {
					summary[key] = v
				}
			}
			return message(summary, false)
		}
		return failure(log, core.Invalid("response_size"))
	}
	return encoded(raw, data, false)
}

func message(data core.Data, bad bool) *sdk.CallToolResult {
	raw, err := json.Marshal(data)
	if err != nil {
		panic("invalid tool result")
	}
	if len(raw) > outputLimit {
		details := core.Data{"fields": []string{"response_size"}}
		if index, ok := core.Object(core.Object(data["error"])["details"])["op_index"].(int); ok {
			details["op_index"] = index
		}
		return message(core.Data{"error": core.Data{"code": core.InvalidRequest, "message": "invalid request", "details": details}}, true)
	}
	return encoded(raw, data, bad)
}
func encoded(raw []byte, data core.Data, bad bool) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: bad, StructuredContent: data, Content: []sdk.Content{&sdk.TextContent{Text: string(raw)}}}
}
