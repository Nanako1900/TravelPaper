package web

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAlbumRangeSyntaxAndSatisfiability(t *testing.T) {
	for _, tc := range []struct {
		raw    string
		status int
		off, n int64
	}{
		{"bytes=1-4", 206, 1, 4}, {"Bytes=3-", 206, 3, 7}, {"bytes=-2", 206, 8, 2},
		{"bytes=-999999999999999999999", 206, 0, 10}, {"bytes=8-99999999999999999999", 206, 8, 2},
		{"bytes=-0", 416, 0, 0}, {"bytes=10-", 416, 0, 0}, {"bytes=100-199", 416, 0, 0},
		{"bytes=9-8", 200, 0, 10}, {"bytes=0-1,4-6", 200, 0, 10}, {"bad", 200, 0, 10}, {"octets=1-3", 200, 0, 10},
		{"bytes=-", 200, 0, 10}, {"bytes=+1-2", 200, 0, 10}, {"bytes=1--3", 200, 0, 10},
	} {
		off, n, status := fileRange([]string{tc.raw}, 10)
		if off != tc.off || n != tc.n || status != tc.status {
			t.Fatalf("%s got %d, %d+%d", tc.raw, status, off, n)
		}
	}
	if _, _, status := fileRange([]string{"bytes=0-1", "bytes=3-5"}, 10); status != 200 {
		t.Fatal("multiple ranges accepted")
	}
}

type albumDeadlineProbe struct {
	*httptest.ResponseRecorder
	reads, writes []time.Time
}

func (p *albumDeadlineProbe) SetReadDeadline(v time.Time) error {
	p.reads = append(p.reads, v)
	return nil
}
func (p *albumDeadlineProbe) SetWriteDeadline(v time.Time) error {
	p.writes = append(p.writes, v)
	return nil
}

func TestAlbumRenewsIdleDeadlines(t *testing.T) {
	probe := &albumDeadlineProbe{ResponseRecorder: httptest.NewRecorder()}
	ctrl := http.NewResponseController(probe)
	start := time.Now()
	b := &albumBody{ReadCloser: io.NopCloser(bytes.NewReader([]byte{1, 2, 3})), control: ctrl, end: start.Add(15 * time.Minute)}
	z := zipResponse{t.Context(), probe, ctrl}
	var one [1]byte
	for range 2 {
		if _, e := b.Read(one[:]); e != nil {
			t.Fatal(e)
		}
		if _, e := z.Write(one[:]); e != nil {
			t.Fatal(e)
		}
	}
	for _, times := range [][]time.Time{probe.reads, probe.writes} {
		if len(times) != 2 || times[0].Before(start.Add(60*time.Second)) || times[1].Before(times[0]) || times[1].After(time.Now().Add(time.Minute)) {
			t.Fatal("missing per-operation timeout")
		}
	}
	b.end = start.Add(time.Second)
	if _, e := b.Read(one[:]); e != nil || !probe.reads[2].Equal(b.end) {
		t.Fatal("lost total upload deadline")
	}
	ctx, cancel := context.WithDeadline(t.Context(), b.end)
	defer cancel()
	z.ctx = ctx
	if _, e := z.Write(one[:]); e != nil || !probe.writes[2].Equal(b.end) || maxZIPDuration != 6*time.Hour {
		t.Fatal("idle renewal extended the overall ZIP deadline")
	}
	cancel()
	if n, e := z.Write(one[:]); n != 0 || !errors.Is(e, context.Canceled) || len(probe.writes) != 3 {
		t.Fatal("ZIP tried to write after cancellation")
	}
}
