package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Build the xref offsets from actual object lengths so variants can change
// one property of a well-formed document without accidentally breaking it.
func pdfBytes(objects []string, trailer string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R %s >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, trailer, start)
	return buf.Bytes()
}

const catalog = "<< /Type /Catalog /Pages 2 0 R >>"

func samplePDF(pages int) []byte {
	objects := []string{catalog, ""}
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", len(objects)+1)
		rgb := []string{"1 0 0", "0 0 1"}[i%2]
		stream := rgb + " rg 0 0 160 20 re f\n"
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 160 20] /Resources << >> /Contents %d 0 R >>", len(objects)+2),
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String())
	return pdfBytes(objects, "")
}

func TestPDFPageOrderAndThumbnail(t *testing.T) {
	data := samplePDF(2)
	f, err := Process(t.Context(), data, "application/pdf", false)
	if err != nil {
		t.Fatal(err)
	}
	if f.MIME != "application/pdf" || !bytes.Equal(data, f.Content) || len(f.Pages) != 2 {
		t.Fatal("PDF content or page count changed")
	}
	if _, _, err = object.Pack(f); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		img image.Image
		red bool
	}{
		{jpegImage(t, f.Thumb, 384, 48), true},
		{jpegImage(t, f.Pages[0], 1600, 200), true},
		{jpegImage(t, f.Pages[1], 1600, 200), false},
	} {
		r, g, b, _ := tc.img.At(8, 8).RGBA()
		if !tc.red {
			r, b = b, r
		}
		if r < 0xf000 || g > 0x1000 || b > 0x1000 {
			t.Fatalf("wrong page color, expected red = %t", tc.red)
		}
	}
}

func TestPDFPageLimits(t *testing.T) {
	f, err := Process(t.Context(), samplePDF(24), "", false)
	if err != nil || len(f.Pages) != 24 {
		t.Fatalf("at limit got %d pages, error %v", len(f.Pages), err)
	}
	requireInvalid(t, samplePDF(25), "", false, "file")
	requireInvalid(t, samplePDF(0), "", false, "file")
}

func TestInvalidPDF(t *testing.T) {
	data := samplePDF(2)
	if _, err := Process(t.Context(), data, "application/pdf", false); err != nil {
		t.Fatal(err)
	}
	requireInvalid(t, data, "application/pdf", true, "file")
	requireInvalid(t, data, "image/jpeg", false, "mime")
	requireInvalid(t, bytes.Replace(data, []byte("1.7"), []byte("x.y"), 1), "", false, "file")
	requireInvalid(t, bytes.TrimSuffix(data, []byte("%%EOF\n")), "", false, "file")
	requireInvalid(t, append(bytes.Clone(data), []byte("<html></html>")...), "", false, "file")
	badXref := append(bytes.Clone(data[:bytes.LastIndex(data, []byte("startxref"))]), []byte("startxref\n0\n%%EOF\n")...)
	requireInvalid(t, badXref, "", false, "file")
	// Keep the first page intact and point page two at a nonexistent object.
	badSecond := bytes.Replace(data, []byte("3 0 R 5 0 R"), []byte("3 0 R 9 0 R"), 1)
	requireInvalid(t, badSecond, "", false, "file")
	requireInvalid(t, []byte("%PDF-1.7\n<html></html>\n%%EOF\n"), "", false, "file")
}

// The synthetic blank page's Standard security dictionary and ID were
// generated with Ghostscript. It opens without prompting for a password.
func TestPDFEmptyUserPasswordRejected(t *testing.T) {
	objects := []string{
		catalog,
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 160 20] /Resources << >> >>",
		`<< /Filter /Standard /V 2 /Length 128 /R 3 /P -4
/O <e600ecc20288ad8b0d64a929c6a83ee2517679aa0218beceea8b7986726a8cdb>
/U <9ab6895887286eddf6d781bf7d08fc6728bf4e5e4e758a4164004e56fffa0108> >>`,
	}
	const id = "/ID [<E6C0D2F981E8DE6FEF343990017BFD9C><E6C0D2F981E8DE6FEF343990017BFD9C>]"
	if _, err := Process(t.Context(), pdfBytes(objects, id), "", false); err != nil {
		t.Fatal(err)
	}
	requireInvalid(t, pdfBytes(objects, id+" /Encrypt 4 0 R"), "", false, "file")
}

func TestPDFIsolation(t *testing.T) {
	type hostSetting struct{}
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), hostSetting{}, true))
	defer cancel()
	cfg := pdfConfig(ctx)
	if cfg.Context.Done() != ctx.Done() || cfg.Context.Value(hostSetting{}) != nil {
		t.Fatal("guest must inherit cancellation without host context values")
	}
	if !reflect.DeepEqual(cfg.FSConfig, wazero.NewFSConfig()) || cfg.Stdout != io.Discard || cfg.Stderr != io.Discard || cfg.MaxTotal != 1 {
		t.Fatal("expected a single worker without mounts or output")
	}
	rt := wazero.NewRuntimeWithConfig(cfg.Context, cfg.RuntimeConfig)
	defer func() {
		if err := rt.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
	}()
	// The same empty WebAssembly module declaring 2048 or 2049 memory pages.
	module := []byte("\x00asm\x01\x00\x00\x00\x05\x04\x01\x00\x80\x10")
	if _, err := rt.CompileModule(ctx, module); err != nil {
		t.Fatal(err)
	}
	module[len(module)-2]++
	if _, err := rt.CompileModule(ctx, module); err == nil || !strings.Contains(err.Error(), "2048") {
		t.Fatalf("expected 2048-page memory ceiling, got %v", err)
	}
}

func TestPDFCancellationClosesGuest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := pdfConfig(ctx)
	rt := wazero.NewRuntimeWithConfig(cfg.Context, cfg.RuntimeConfig)
	defer func() {
		if err := rt.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
	}()
	// Minimal module exporting an empty function called "run". Use a
	// finite function so the test also finishes if cancellation is broken.
	mod, err := rt.Instantiate(ctx, []byte("\x00asm\x01\x00\x00\x00"+
		"\x01\x04\x01\x60\x00\x00\x03\x02\x01\x00"+
		"\x07\x07\x01\x03run\x00\x00\x0a\x04\x01\x02\x00\x0b"))
	if err != nil {
		t.Fatal(err)
	}
	run := mod.ExportedFunction("run")
	if _, err = run.Call(cfg.Context); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err = run.Call(cfg.Context); !errors.Is(err, context.Canceled) || !mod.IsClosed() {
		t.Fatalf("canceled context left WebAssembly running, error %v", err)
	}
}

func TestPDFProcessingDeadline(t *testing.T) {
	data := samplePDF(2)
	f, err := processPDF(t.Context(), data, time.Nanosecond)
	var step *diagnostic.StepError
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &step) || step.Module != "media" ||
		step.Step != "render document" || !reflect.DeepEqual(f, object.File{}) {
		t.Fatalf("expected render timeout and empty result, error %v", err)
	}
	if _, err = Process(t.Context(), data, "", false); err != nil {
		t.Fatalf("next document failed after render timeout, error %v", err)
	}
}
