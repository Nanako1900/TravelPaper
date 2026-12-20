package media

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const pdfBudget = 20 * time.Second

var (
	pdfHeader = regexp.MustCompile(`^%PDF-(1\.[0-7]|2\.0)[\r\n]`)
	// Share compiled code only. A new runtime per document gives the worker
	// the request's deadline as well as an isolated linear memory.
	pdfCode = wazero.NewCompilationCache()
)

// Wazero can inherit optional host capabilities (including pre-opened
// sockets) from context values. Forward only cancellation and deadlines.
type guestContext struct{ context.Context }

func (guestContext) Value(any) any { return nil }

func pdfConfig(ctx context.Context) webassembly.Config {
	return webassembly.Config{
		Context:  guestContext{ctx},
		MaxTotal: 1,
		// Leaving FSConfig nil would mount the entire host root. No sockets,
		// guest output or file paths are needed for an in-memory render.
		FSConfig: wazero.NewFSConfig(),
		Stdout:   io.Discard,
		Stderr:   io.Discard,
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
			WithMemoryLimitPages(2048). // 128 MiB in 64 KiB pages
			WithCloseOnContextDone(true).
			WithCompilationCache(pdfCode),
	}
}

func processPDF(parent context.Context, data []byte, budget time.Duration) (f object.File, err error) {
	if !pdfHeader.Match(data) || !bytes.HasSuffix(bytes.TrimRight(data, " \t\r\n\f\x00"), []byte("%%EOF")) {
		return object.File{}, core.Invalid("file")
	}
	// The worker inherits the pool context, not the borrow context. Start
	// the processing budget after compiling the trusted, embedded module
	// and before passing any user bytes to the worker.
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	pool, err := webassembly.Init(pdfConfig(ctx))
	if err != nil {
		return object.File{}, diagnostic.At("media", "initialize renderer", err)
	}
	timer := time.AfterFunc(budget, func() { cancel(context.DeadlineExceeded) })
	defer timer.Stop()
	// Pool.Close closes all open instances and documents before terminating
	// the runtime. Each page's bitmap has a shorter lifetime (see renderPage).
	defer func() {
		closeErr := pool.Close()
		if ctx.Err() != nil {
			f, err = object.File{}, diagnostic.At("media", "render document", context.Cause(ctx))
		} else if err == nil && closeErr != nil {
			f, err = object.File{}, diagnostic.At("media", "close renderer", closeErr)
		}
	}()
	return renderDocument(ctx, pool, data)
}

func renderDocument(ctx context.Context, pool pdfium.Pool, data []byte) (object.File, error) {
	worker, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		return object.File{}, diagnostic.At("media", "start renderer", err)
	}
	doc, err := worker.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return object.File{}, core.Invalid("file")
	}
	n := validPageCount(worker, doc.Document)
	if n == 0 {
		return object.File{}, core.Invalid("file")
	}
	f := object.File{MIME: "application/pdf", Content: data}
	for i := range n {
		if err = renderPage(ctx, worker, doc.Document, i, &f); err != nil {
			return object.File{}, err
		}
	}
	return f, nil
}

func validPageCount(worker pdfium.Pdfium, doc references.FPDF_DOCUMENT) int {
	// PDFium will otherwise repair broken cross references and open some
	// encrypted documents with an empty user password.
	xref, err := worker.FPDF_DocumentHasValidCrossReferenceTable(&requests.FPDF_DocumentHasValidCrossReferenceTable{Document: doc})
	if err != nil || !xref.DocumentHasValidCrossReferenceTable {
		return 0
	}
	security, err := worker.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: doc})
	if err != nil || security.SecurityHandlerRevision != -1 {
		return 0
	}
	count, err := worker.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc})
	if err != nil || count.PageCount < 1 || count.PageCount > object.MaxPages {
		return 0
	}
	return count.PageCount
}

func renderPage(ctx context.Context, worker pdfium.Pdfium, doc references.FPDF_DOCUMENT, index int, f *object.File) error {
	page, err := worker.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:        requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: index}},
		Width:       pageEdge,
		Height:      pageEdge,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_RENDER_LIMITEDIMAGECACHE,
	})
	if err != nil {
		return core.Invalid("file")
	}
	defer page.Cleanup()
	return addPreview(ctx, f, page.Result.RenderedImage)
}
