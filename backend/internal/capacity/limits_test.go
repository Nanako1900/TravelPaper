package capacity

import (
	"errors"
	"io/fs"
	"math"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestQuotaAcceptsBoundaryOnlyAndRejectsOverflow(t *testing.T) {
	q := Quotas{Account: 10, Site: 20}
	if !q.Allows(9, 19, 1) || q.Allows(10, 19, 1) || q.Allows(9, 20, 1) || q.Allows(1, 2, math.MaxInt64) ||
		q.Allows(1, 2, 0) || q.Allows(-1, 1, 1) || q.Allows(1, math.MaxInt64, 1) ||
		(Quotas{}).Allows(50_000_000_000, 50_000_000_000, 1) || (Quotas{}).Allows(0, 200_000_000_000, 1) {
		t.Fatal("quota boundary violated")
	}
}

func TestDiskReservesConcurrentWritesAndFailsClosed(t *testing.T) {
	d := &Disk{floor: 100, free: func() (uint64, error) { return 200, nil }}
	release, err := d.Reserve(100)
	if err != nil {
		t.Fatal(err)
	}
	rejected := func(n int64) {
		t.Helper()
		if put, failure := d.Reserve(n); put != nil || !errors.Is(failure, core.ErrStorageUnavailable) {
			t.Fatalf("reservation of %d bytes must be denied", n)
		}
	}
	rejected(1)
	release()
	rejected(101)
	release, err = d.Reserve(100)
	if err != nil {
		t.Fatal(err)
	}
	release()
	d.free = func() (uint64, error) { return 99, nil }
	rejected(0)
	d.free = func() (uint64, error) { return 1000, fs.ErrPermission }
	rejected(1)
}

func TestLocalMeasuresSpecifiedVolumeAndRejectsMissingDirectory(t *testing.T) {
	d := Local(t.TempDir(), 1)
	release, err := d.Reserve(1)
	if err != nil {
		t.Fatal(err)
	}
	release()
	d = Local(t.TempDir()+"/absent", 1)
	if _, err = d.Reserve(1); !errors.Is(err, core.ErrStorageUnavailable) {
		t.Fatal("stat failure must not authorize upload")
	}
}
