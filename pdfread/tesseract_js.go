//go:build js && wasm

package pdfread

import (
	"context"
	"errors"
	"image"
)

// Tesseract is the tesseract program as OCR; in the browser there is no
// program to run, so it reads nothing. It is retained for consumers
// that ask for the CLI by name; PreferredOCR never picks it, here or
// anywhere (docs/OCR.md).
type Tesseract struct {
	Path     string
	Language string
}

// InstalledTesseract: none in the browser.
func InstalledTesseract() (*Tesseract, bool) { return nil, false }

// UseLanguage: none in the browser.
func (t *Tesseract) UseLanguage(string) bool { return false }

// Languages: none in the browser.
func (t *Tesseract) Languages() []string { return nil }

var errNoTesseract = errors.New("tesseract: no programs to run in the browser")

func (t *Tesseract) HOCR(context.Context, image.Image) (string, error) { return "", errNoTesseract }

// HOCRAt: none in the browser.
func (t *Tesseract) HOCRAt(context.Context, image.Image, float64) (string, error) {
	return "", errNoTesseract
}
