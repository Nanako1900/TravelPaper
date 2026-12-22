//go:build integration

package contract_test

import (
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func TestAttachmentDecodeBudgetReturns413BeforeReadingPixels(t *testing.T) {
	s := devSite(t)
	who := s.login(t, "阿树")
	book := textField(t, s.call(t, who, "createBook", "", exampleBook, 201).body, "id")
	// A 16-bit PNG with 26 million pixels passes the dimension check but
	// exceeds the decode budget. A missing raster must not mask that error.
	file := b4PNG(t)
	header := file.file[:33]
	binary.BigEndian.PutUint32(header[16:], 6500)
	binary.BigEndian.PutUint32(header[20:], 4000)
	header[24] = 16
	binary.BigEndian.PutUint32(header[29:], crc32.ChecksumIEEE(header[12:29]))
	file.file = append(header, file.file[len(file.file)-12:]...)
	out := file.send(t, s, who, "uploadAttachment", book, 413)
	wantFields(t, out.body, object{"error": object{"code": "payload_too_large", "message": "request body too large", "details": object{"fields": []any{"body"}}}})
	if out.header.Get("X-Change-Set") != "" {
		t.Fatal("rejected image created a change set")
	}
	b4Objects(t, s, 0)
}
