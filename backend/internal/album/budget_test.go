package album

import (
	"context"
	"encoding/binary"
	"errors"
	"image/color"
	"strconv"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestAlbumCameraDecodeLimits(t *testing.T) {
	for _, typ := range []string{"image/jpeg", "image/heic", "image/heif"} {
		limit := frameLimit(typ, color.NRGBAModel, heifLayout{total: 12 << 20}, 12<<20)
		if limit < 5712*4284 || limit >= 8064*6048 {
			t.Errorf("unexpected %s frame limit %d", typ, limit)
		}
	}
}

func TestAlbumBudgetAccountsForBitDepthAndCodecCopies(t *testing.T) {
	limit := func(typ string, model color.Model) int {
		return frameLimit(typ, model, heifLayout{}, 402<<10)
	}
	const pixels = 7000 * 7000
	if limit("image/png", color.NRGBA64Model) >= pixels || limit("image/png", color.RGBA64Model) != limit("image/png", color.NRGBA64Model) || limit("image/png", color.RGBAModel) < pixels {
		t.Fatal("16-bit PNG budget does not reflect its storage size")
	}
	if limit("image/tiff", color.Gray16Model) > tiffPixels || limit("image/tiff", color.GrayModel) > tiffPixels || frameLimit("image/tiff", color.RGBA64Model, heifLayout{}, decodeBytes) != 0 {
		t.Fatal("TIFF strips and file were not budgeted")
	}
	// The grid's config can describe 8-bit RGB even when a tile or auxiliary
	// depth property says otherwise. Decode must use the lower limit.
	box := func(tag string, p []byte) []byte {
		size := len(p) + 8
		if size < 8 || size > maxHEIFHeader {
			t.Fatal("oversized test box")
			return nil
		}
		b := binary.BigEndian.AppendUint32(nil, uint32(size))
		return append(append(b, tag...), p...)
	}
	hvcc := make([]byte, 19)
	hvcc[17] = 2
	for _, property := range [][]byte{box("pixi", []byte{0, 0, 0, 0, 3, 10, 10, 10}), box("hvcC", hvcc)} {
		var info heifLayout
		if !info.parseMeta(box("iprp", box("ipco", property)), 1024) || !info.deep {
			t.Fatal("HEIF depth property lost")
		}
		low := limit("image/heic", color.NRGBAModel)
		high := frameLimit("image/heic", color.NRGBAModel, info, 1024)
		if high*2 > low || high <= 0 || high != limit("image/heic", color.NRGBA64Model) {
			t.Fatalf("HEIF depth limits %d and %d", low, high)
		}
	}
}

func TestAlbumUploadAndZIPCapacityIndependent(t *testing.T) {
	s := New(nil, nil)
	for range cap(s.downloads) {
		s.downloads <- struct{}{}
	}
	// Two simultaneous PUTs remain possible even with all ZIP slots in use.
	for range 2 {
		if err := s.startUpload("a"); err != nil {
			t.Fatal(err)
		}
	}
	if p, ok := errors.AsType[*core.Error](s.startUpload("a")); !ok || p.Code != UploadInProgress {
		t.Fatal("third PUT should be throttled per account")
	}
	for i := 2; i < cap(s.uploads); i++ {
		if err := s.startUpload(strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if p, ok := errors.AsType[*core.Error](s.startUpload("b")); !ok || p.Code != ServerBusy {
		t.Fatal("global throttle did not distinguish the account limit")
	}
	s.endUpload("a")
	s.endUpload("a")
	if _, ok := s.uploading["a"]; ok {
		t.Fatal("idle account retained")
	}
	if err := s.startUpload("b"); err != nil {
		t.Fatal(err)
	}
}

func TestAlbumDecoderGateHonorsCancellation(t *testing.T) {
	s := New(nil, nil)
	if err := s.enterDecoder(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer s.leaveDecoder()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := s.enterDecoder(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("worker did not cancel while waiting for the original decoder")
	}
	if cap(s.clientDecoder) != 1 || s.clientDecoder == s.decoder {
		t.Fatal("client JPEGs need a single independent slot")
	}
	s.clientDecoder <- struct{}{}
	defer func() { <-s.clientDecoder }()
	if _, err := s.sanitizedClientJPEG(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("preview did not cancel while waiting for the client decoder")
	}
	waiting, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.sanitizedClientJPEG(waiting, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("a second client JPEG did not honor its queue deadline")
	}
}
