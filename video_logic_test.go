package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProbeVideoMetadata(t *testing.T) {
	data := []byte(`{"streams":[{"codec_type":"video","width":100,"height":100,"disposition":{"attached_pic":1}},{"codec_type":"video","width":1920,"height":1080,"duration":"2.375"},{"codec_type":"audio"}],"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","duration":"3.000"}}`)
	v, err := parseVideoProbe(data, "a.mp4", "application/octet-stream")
	if err != nil || v.Width != 1920 || v.Height != 1080 || v.Duration != 2.375 || v.MIME != "video/mp4" || v.NoSound {
		t.Fatalf("%+v %v", v, err)
	}
}
func TestProbeMKVFallback(t *testing.T) {
	data := []byte(`{"streams":[{"codec_type":"video","width":320,"height":240,"duration":"N/A"}],"format":{"format_name":"matroska,webm","duration":"4.125"}}`)
	v, err := parseVideoProbe(data, "a.mkv", "application/octet-stream")
	if err != nil || v.Duration != 4.125 || v.MIME != "video/x-matroska" || !v.NoSound {
		t.Fatalf("%+v %v", v, err)
	}
	v, err = parseVideoProbe(data, "a.webm", "application/octet-stream")
	if err != nil || v.MIME != "video/webm" {
		t.Fatalf("%+v %v", v, err)
	}
}
func TestRejectInvalidVideoMetadata(t *testing.T) {
	for _, data := range []string{`invalid`, `{"streams":[{"codec_type":"audio"}],"format":{"format_name":"mp4","duration":"2"}}`, `{"streams":[{"codec_type":"video","width":320,"height":240,"disposition":{"attached_pic":1}}],"format":{"format_name":"mp4","duration":"2"}}`, `{"streams":[{"codec_type":"video","width":0,"height":240}],"format":{"format_name":"mp4","duration":"2"}}`, `{"streams":[{"codec_type":"video","width":320,"height":240}],"format":{"format_name":"mp4","duration":"NaN"}}`, `{"streams":[{"codec_type":"video","width":320,"height":240}],"format":{"format_name":"mp4","duration":"0"}}`, `{"streams":[{"codec_type":"video","width":320,"height":240}],"format":{"format_name":"gif","duration":"2"}}`} {
		if _, err := parseVideoProbe([]byte(data), "a.mp4", "video/mp4"); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}
func TestMediaFlagValidation(t *testing.T) {
	for _, c := range []struct{ v, d, p, f, ok bool }{{true, false, false, true, true}, {false, false, true, true, true}, {false, true, false, false, true}, {true, true, false, false, false}, {true, false, true, false, false}, {false, true, false, true, false}, {false, true, true, false, false}, {false, false, false, false, true}} {
		if (validateMediaFlags(c.v, c.d, c.p, c.f) == nil) != c.ok {
			t.Errorf("%+v", c)
		}
	}
}
func TestVideoCandidates(t *testing.T) {
	if !videoCandidate("A.MKV", "application/octet-stream") || !videoCandidate("a.dat", "video/mp4") || videoCandidate("a.zip", "application/zip") || videoCandidate("a.jpg", "image/jpeg") {
		t.Fatal("wrong selection")
	}
}
func TestFastStart(t *testing.T) {
	box := func(name string) []byte {
		b := make([]byte, 8)
		binary.BigEndian.PutUint32(b, 8)
		copy(b[4:], name)
		return b
	}
	for _, c := range []struct {
		b    []byte
		want bool
	}{{append(box("ftyp"), box("moov")...), true}, {append(box("mdat"), box("moov")...), false}, {[]byte{0, 0, 0, 7, 'm', 'o', 'o', 'v'}, false}, {[]byte{0, 0, 0, 40, 'm', 'o', 'o', 'v'}, false}, {nil, false}} {
		if mp4FastStart(bytes.NewReader(c.b), int64(len(c.b))) != c.want {
			t.Errorf("%v", c)
		}
	}
}
func TestRealFFprobe(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe unavailable")
	}
	for _, c := range []struct {
		name, mime string
		args       []string
		fast       bool
	}{{"vídeo con espacios.mp4", "video/mp4", []string{"-c:v", "mpeg4", "-movflags", "+faststart"}, true}, {"normal.mp4", "video/mp4", []string{"-c:v", "mpeg4"}, false}, {"video.mkv", "video/x-matroska", []string{"-c:v", "mpeg4"}, false}} {
		path := filepath.Join(t.TempDir(), c.name)
		args := append([]string{"-v", "error", "-f", "lavfi", "-i", "color=c=red:s=64x48:r=10", "-t", "1", "-an"}, c.args...)
		args = append(args, path)
		if b, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
			t.Fatalf("generate: %v %s", err, b)
		}
		v, err := probeVideo(context.Background(), ffprobe, path, "application/octet-stream")
		if err != nil || v.Width != 64 || v.Height != 48 || v.Duration != 1 || v.MIME != c.mime || !v.NoSound {
			t.Fatalf("%+v %v", v, err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			t.Fatal(err)
		}
		if mp4FastStart(f, info.Size()) != c.fast {
			t.Errorf("wrong streaming hint: %s", c.name)
		}
		f.Close()
	}
}
