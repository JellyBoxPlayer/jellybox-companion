package audio

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseFFprobe(t *testing.T) {
	out := []byte(`{"streams":[
		{"codec_type":"audio","codec_name":"flac","sample_rate":"96000","channels":2,"bits_per_raw_sample":"24","sample_fmt":"s32","tags":{"CUESHEET":"FILE x"}},
		{"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}}],
		"format":{"format_name":"flac","duration":"2520.5","tags":{"ARTIST":"Radiohead","album":"Kid A"}}}`)
	info, err := parseFFprobe(out)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Lossless || info.SampleRate != 96000 || info.BitDepth != 24 || info.Duration != 2520.5 || !info.HasCover {
		t.Fatalf("info = %+v", info)
	}
	if info.Tag("artist") != "Radiohead" || info.Tag("ALBUM") != "Kid A" || info.Tag("cuesheet") != "FILE x" {
		t.Fatalf("tags = %v", info.Tags)
	}
}

func TestParseFFprobeNoAudio(t *testing.T) {
	if _, err := parseFFprobe([]byte(`{"streams":[{"codec_type":"video"}],"format":{}}`)); err != ErrNoAudio {
		t.Fatalf("err = %v", err)
	}
}

func TestProbeRealFile(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	path := filepath.Join(t.TempDir(), "tone.flac")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=2:sample_rate=44100",
		"-ac", "2", "-sample_fmt", "s16", "-metadata", "TITLE=Tone", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	info, err := FFprobe{}.Probe(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Codec != "flac" || info.SampleRate != 44100 || info.Channels != 2 || info.BitDepth != 16 || info.Tag("title") != "Tone" {
		t.Fatalf("info = %+v", info)
	}
	if info.Duration < 1.9 || info.Duration > 2.1 {
		t.Fatalf("duration = %f", info.Duration)
	}

	junk := filepath.Join(t.TempDir(), "x.flac")
	os.WriteFile(junk, []byte("not audio"), 0o644)
	if _, err := (FFprobe{}).Probe(context.Background(), junk); err == nil {
		t.Fatal("junk file should fail")
	}
}
