// Package capacity defines limits shared by attachments and the album.
package capacity

import (
	"sync"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Defaults are decimal gigabytes and megabytes, matching album configuration.
const (
	DefaultAccountGB = 50
	DefaultSiteGB    = 200
	DefaultFreeMB    = 1000
)

// Quotas counts logical bytes. A zero-value configuration uses safe defaults.
type Quotas struct {
	Account, Site int64
}

// Allows checks headroom without overflowing on an already full site.
func (q Quotas) Allows(account, site, added int64) bool {
	if q.Account == 0 {
		q.Account = DefaultAccountGB * 1_000_000_000
	}
	if q.Site == 0 {
		q.Site = DefaultSiteGB * 1_000_000_000
	}
	return added > 0 && account >= 0 && site >= account && added <= q.Account-account && added <= q.Site-site
}

// Disk tracks writes in flight on the local volume. A nil Disk means remote
// storage. Do not hold the mutex over the stream or a database transaction.
type Disk struct {
	free     func() (uint64, error)
	floor    uint64
	mu       sync.Mutex
	reserved uint64
}

// Local measures space available to the serving user on the attachment volume.
func Local(path string, minimum int64) *Disk {
	if minimum <= 0 {
		minimum = DefaultFreeMB * 1_000_000
	}
	return &Disk{floor: uint64(minimum), free: func() (uint64, error) { return available(path) }}
}

// Reserve refuses a write that would consume the safety margin. Existing
// transfers may already have written some bytes, so this errs on the safe side.
func (d *Disk) Reserve(size int64) (func(), error) {
	if d == nil {
		return func() {}, nil
	}
	if size < 0 {
		return nil, core.ErrStorageUnavailable
	}
	n := uint64(size)
	d.mu.Lock()
	defer d.mu.Unlock()
	free, err := d.free()
	if err != nil || free < d.floor || free-d.floor < d.reserved || free-d.floor-d.reserved < n {
		return nil, core.ErrStorageUnavailable
	}
	d.reserved += n
	return func() {
		d.mu.Lock()
		d.reserved -= n
		d.mu.Unlock()
	}, nil
}
