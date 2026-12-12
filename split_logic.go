package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
)

const telegramGB int64 = 1000 * 1024 * 1024

func splitByteLimit(gb int) (int64, error) {
	if gb != 2 && gb != 4 {
		return 0, fmt.Errorf("--split-size must be 2 or 4 (2000 or 4000 MiB)")
	}
	return int64(gb) * telegramGB, nil
}

type uploadPart struct {
	Name          string
	Offset, Size  int64
	Number, Total int64
}

func uploadPartCount(size, limit int64) int64 {
	// Callers validate positive sizes and limits; avoid size+limit overflow.
	return 1 + (size-1)/limit
}

func uploadPartAt(file localFile, limit, index int64) uploadPart {
	total := uploadPartCount(file.Size, limit)
	offset := index * limit
	size := file.Size - offset
	if size > limit {
		size = limit
	}
	name := filepath.Base(file.Path)
	if total > 1 {
		name = fmt.Sprintf("%s.%03d", name, index+1)
	}
	return uploadPart{Name: name, Offset: offset, Size: size, Number: index + 1, Total: total}
}

// A split file is a barrier: earlier jobs complete first; later jobs cannot
// start until every part has been acknowledged. Ordinary batches are unchanged.
func uploadBatchEnd(files []localFile, start, concurrency int, limit int64) int {
	if files[start].Size > limit {
		return start + 1
	}
	end := start + 1
	for end < len(files) && end-start < concurrency && files[end].Size <= limit {
		end++
	}
	return end
}

// The callback must return only after the send has been acknowledged. A failed
// or cancelled part prevents all subsequent parts from being submitted.
// SectionReader exposes exactly the intended byte range, without temp files.
func forEachUploadPart(ctx context.Context, file localFile, limit int64, source io.ReaderAt, send func(uploadPart, io.Reader) error) error {
	if file.Size <= 0 || limit <= 0 {
		return fmt.Errorf("invalid file size or split limit")
	}
	total := uploadPartCount(file.Size, limit)
	for i := int64(0); i < total; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		part := uploadPartAt(file, limit, i)
		if err := send(part, io.NewSectionReader(source, part.Offset, part.Size)); err != nil {
			return fmt.Errorf("%s (part %d/%d): %w", part.Name, part.Number, part.Total, err)
		}
	}
	return nil
}
