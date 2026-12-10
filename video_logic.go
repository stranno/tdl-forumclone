package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type videoInfo struct {
	Duration           float64
	Width, Height      int
	MIME               string
	Streaming, NoSound bool
}

type probeOutput struct {
	Streams []struct {
		CodecType   string `json:"codec_type"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		Duration    string `json:"duration"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
	Format struct {
		Name     string `json:"format_name"`
		Duration string `json:"duration"`
	} `json:"format"`
}

func validDuration(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	return v
}

func hasFormat(formats, name string) bool {
	for _, s := range strings.Split(formats, ",") {
		if s == name {
			return true
		}
	}
	return false
}

func probeMIME(formats, path, detected string) string {
	if strings.HasPrefix(detected, "video/") {
		return detected
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case hasFormat(formats, "mov"), hasFormat(formats, "mp4"):
		switch ext {
		case ".mov":
			return "video/quicktime"
		case ".3gp":
			return "video/3gpp"
		case ".3g2":
			return "video/3gpp2"
		default:
			return "video/mp4"
		}
	case hasFormat(formats, "matroska"), hasFormat(formats, "webm"):
		if ext == ".webm" {
			return "video/webm"
		}
		return "video/x-matroska"
	case hasFormat(formats, "avi"):
		return "video/x-msvideo"
	case hasFormat(formats, "mpegts"):
		return "video/mp2t"
	case hasFormat(formats, "mpeg"), hasFormat(formats, "mpegvideo"):
		return "video/mpeg"
	case hasFormat(formats, "flv"):
		return "video/x-flv"
	case hasFormat(formats, "asf"):
		return "video/x-ms-asf"
	case hasFormat(formats, "ogg"):
		return "video/ogg"
	case hasFormat(formats, "h264"):
		return "video/h264"
	case hasFormat(formats, "hevc"):
		return "video/h265"
	default:
		return "" // Never invent an MP4 MIME for an unknown container.
	}
}

func videoCandidate(path, mime string) bool {
	if strings.HasPrefix(mime, "video/") {
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v", ".mov", ".mkv", ".webm", ".avi", ".mpg", ".mpeg", ".ts", ".mts", ".m2ts", ".3gp", ".3g2", ".flv", ".wmv", ".asf", ".ogv", ".vob", ".mxf", ".hevc", ".h264":
		return true
	}
	return false
}

func parseVideoProbe(data []byte, path, detected string) (videoInfo, error) {
	var p probeOutput
	if err := json.Unmarshal(data, &p); err != nil {
		return videoInfo{}, fmt.Errorf("invalid ffprobe JSON: %w", err)
	}
	// An album cover or a single still image is not a regular video.
	if strings.HasPrefix(detected, "image/") || strings.Contains(p.Format.Name, "_pipe") || hasFormat(p.Format.Name, "image2") || hasFormat(p.Format.Name, "gif") || hasFormat(p.Format.Name, "apng") {
		return videoInfo{}, errors.New("image or animation, not a regular video")
	}
	mime := probeMIME(p.Format.Name, path, detected)
	if mime == "" {
		return videoInfo{}, fmt.Errorf("unrecognized video MIME for container %q", p.Format.Name)
	}
	audio := false
	for _, s := range p.Streams {
		if s.CodecType == "audio" {
			audio = true
		}
	}
	for _, s := range p.Streams {
		if s.CodecType != "video" || s.Disposition.AttachedPic != 0 || s.Width <= 0 || s.Height <= 0 || s.Width > math.MaxInt32 || s.Height > math.MaxInt32 {
			continue
		}
		dur := validDuration(s.Duration)
		if dur == 0 {
			dur = validDuration(p.Format.Duration)
		}
		if dur == 0 {
			continue
		}
		return videoInfo{Duration: dur, Width: s.Width, Height: s.Height, MIME: mime, NoSound: !audio}, nil
	}
	return videoInfo{}, errors.New("no real video stream with positive duration and dimensions")
}

func probeVideo(ctx context.Context, exe, path, detected string) (videoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	// Pass the path as an argument, never through a shell. Only local file protocols.
	cmd := exec.CommandContext(ctx, exe, "-v", "error", "-protocol_whitelist", "file", "-show_entries", "stream=codec_type,width,height,duration:stream_disposition=attached_pic:format=format_name,duration", "-of", "json", "-i", path)
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return videoInfo{}, ctx.Err()
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return videoInfo{}, fmt.Errorf("ffprobe: %w: %s", err, strings.TrimSpace(string(e.Stderr)))
		}
		return videoInfo{}, fmt.Errorf("ffprobe: %w", err)
	}
	return parseVideoProbe(b, path, detected)
}

// A conservative streaming hint: a top-level MP4 moov box precedes media data.
// This does not guarantee codec support in a Telegram client.
func mp4FastStart(r io.ReaderAt, size int64) bool {
	var h [16]byte
	for pos, boxes := int64(0), 0; pos <= size-8 && boxes < 4096; boxes++ {
		if _, err := r.ReadAt(h[:8], pos); err != nil {
			return false
		}
		n := uint64(binary.BigEndian.Uint32(h[:4]))
		header := uint64(8)
		if n == 1 {
			if size-pos < 16 {
				return false
			}
			if _, err := r.ReadAt(h[8:16], pos+8); err != nil {
				return false
			}
			n = binary.BigEndian.Uint64(h[8:16])
			header = 16
		}
		if n == 0 {
			n = uint64(size - pos)
		}
		if n < header || n > uint64(size-pos) {
			return false
		}
		switch string(h[4:8]) {
		case "moov":
			return true
		case "mdat":
			return false
		}
		pos += int64(n)
	}
	return false
}

func validateMediaFlags(video, document, photo, ffprobe bool) error {
	if document && (video || photo || ffprobe) {
		return errors.New("--document cannot be combined with --video, --photo or --ffprobe")
	}
	if video && photo {
		return errors.New("--video cannot be combined with --photo; use --ffprobe --photo for mixed folders")
	}
	return nil
}
