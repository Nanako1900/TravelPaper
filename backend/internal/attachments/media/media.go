// Package media validates uploads and builds the representations kept together
// in a private attachment object. Only a PDF retains its original bytes.
package media

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/imagebudget"
)

// ErrTooLarge identifies a file over its byte limit or image decode budget.
var ErrTooLarge = errors.New("attachment too large")

// Decoded images and PDF runtimes need much more memory than their inputs.
// Serialize each independently so a document cannot block all photo uploads.
var (
	imageSlot = imagebudget.DecoderSlot()
	pdfSlot   = make(chan struct{}, 1)
)

// Process checks content before trusting a declared type. The caller must
// keep data immutable until the returned file has been packed.
func Process(ctx context.Context, data []byte, declared string, photo bool) (object.File, error) {
	if len(data) > object.MaxFileBytes {
		return object.File{}, ErrTooLarge
	}
	actual := http.DetectContentType(data)
	slot := imageSlot
	switch actual {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	case "application/pdf":
		if photo {
			return object.File{}, core.Invalid("file")
		}
		slot = pdfSlot
	default:
		return object.File{}, core.Invalid("file")
	}
	if declared != "" {
		name, _, err := mime.ParseMediaType(declared)
		if err != nil || (name != actual && name != "application/octet-stream") {
			return object.File{}, core.Invalid("mime")
		}
	}
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return object.File{}, diagnostic.At("media", "wait for decoder", ctx.Err())
	}
	if err := ctx.Err(); err != nil {
		return object.File{}, diagnostic.At("media", "start decoder", err)
	}
	if actual == "application/pdf" {
		return processPDF(ctx, data, pdfBudget)
	}
	return processImage(ctx, data, actual, photo)
}
