package epub

import (
	"archive/zip"
	"context"
	"errors"
	"io"
)

var ErrImportLimit = errors.New("EPUB exceeds import limits")

// ParseLocal validates the actual ZIP expansion before parsing a mobile import.
func ParseLocal(ctx context.Context, filename string) (*Book, error) {
	if err := checkArchive(ctx, filename); err != nil {
		return nil, err
	}
	return parse(filename, (16<<20)+1)
}

func checkArchive(ctx context.Context, filename string) error {
	const maxEntry = 16 << 20
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) > 4096 {
		return ErrImportLimit
	}
	remaining := int64(256 << 20)
	for _, file := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		budget := min(remaining, maxEntry)
		if file.UncompressedSize64 > uint64(budget) {
			return ErrImportLimit
		}
		reader, err := file.Open()
		if err != nil {
			return err
		}
		read, err := io.Copy(io.Discard, io.LimitReader(reader, budget+1))
		reader.Close()
		if read > budget {
			return ErrImportLimit
		}
		if err != nil {
			return err
		}
		remaining -= read
	}
	return nil
}
