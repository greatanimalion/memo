package ffmpeg

import (
	"strings"
	"testing"
)

func TestBuildSpecAllOps(t *testing.T) {
	dir := t.TempDir()
	input := dir + "/input.mp4"

	cases := []struct {
		op     string
		params map[string]any
		output string
		mime   string
		steps  int
		arg    string
	}{
		{"transcode", map[string]any{"container": "webm", "videoCodec": "libvpx-vp9", "rowMt": true}, "output.webm", "video/webm", 1, "-row-mt"},
		{"proxy", map[string]any{"scale": 0.5, "maxWidth": 1280, "maxHeight": 720}, "proxy.mp4", "video/mp4", 1, "+faststart"},
		{"extract-audio", map[string]any{"streamIndex": 0}, "audio.wav", "audio/wav", 1, "pcm_f32le"},
		{"encode-audio", map[string]any{"codec": "eac3", "channels": 6, "bitrateKbps": 640, "sampleRate": 48000, "dialnorm": -24}, "audio.ec3", "audio/eac3", 1, "5.1(side)"},
		{"stabilize", map[string]any{"smoothing": 12}, "stabilized.mp4", "video/mp4", 2, "vidstabtransform"},
		{"extract-range", map[string]any{"startTime": 1.5, "duration": 3.0}, "output.mp4", "video/mp4", 1, "-t"},
		{"extract-frame", map[string]any{"timestamp": 2.5, "format": "png"}, "frame.png", "image/png", 1, "-vframes"},
		{"convert-audio", map[string]any{"format": "ogg", "bitrate": "128k"}, "output.ogg", "audio/ogg", 1, "libvorbis"},
	}

	for _, tc := range cases {
		t.Run(tc.op, func(t *testing.T) {
			job := &Job{Op: tc.op, Dir: dir, InputPath: input, Params: tc.params}
			spec, err := buildSpec(job)
			if err != nil {
				t.Fatalf("buildSpec(%s): %v", tc.op, err)
			}
			if spec.outputName != tc.output {
				t.Errorf("outputName = %q, want %q", spec.outputName, tc.output)
			}
			if spec.mime != tc.mime {
				t.Errorf("mime = %q, want %q", spec.mime, tc.mime)
			}
			if len(spec.steps) != tc.steps {
				t.Fatalf("steps = %d, want %d", len(spec.steps), tc.steps)
			}
			joined := ""
			for _, step := range spec.steps {
				joined += strings.Join(step.args, " ") + "\n"
			}
			if !strings.Contains(joined, tc.arg) {
				t.Errorf("args missing %q:\n%s", tc.arg, joined)
			}
		})
	}
}

func TestBuildSpecRejectsUnknownOp(t *testing.T) {
	job := &Job{Op: "nope", Dir: t.TempDir(), InputPath: "input.mp4"}
	if _, err := buildSpec(job); err == nil {
		t.Fatal("expected error for unknown op")
	}
}
