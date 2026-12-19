package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"memo/internal/config"
)

type ExportAudioRequest struct {
	Format     string  `json:"format"`
	Encoder    string  `json:"encoder"`
	SampleRate int     `json:"sampleRate"`
	Channels   int     `json:"channels"`
	Bitrate    float64 `json:"bitrate"`
	BitDepth   int     `json:"bitDepth"`
}

type ExportRequest struct {
	Format           string              `json:"format"`
	Codec            string              `json:"codec"`
	Encoder          string              `json:"encoder"`
	Width            int                 `json:"width"`
	Height           int                 `json:"height"`
	FrameRate        float64             `json:"frameRate"`
	Bitrate          float64             `json:"bitrate"`
	RateControl      string              `json:"rateControl"`
	MaxBitrate       float64             `json:"maxBitrate"`
	Quality          float64             `json:"quality"`
	EncodeMode       string              `json:"encodeMode"`
	KeyframeInterval int                 `json:"keyframeInterval"`
	Title            string              `json:"title"`
	FrameFormat      string              `json:"frameFormat"`
	Audio            *ExportAudioRequest `json:"audio,omitempty"`
}

func PlatformName() string {
	switch runtime.GOOS {
	case "windows":
		return "win32"
	case "darwin":
		return "darwin"
	default:
		return "linux"
	}
}

func canonicalVideoCodec(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "h264", "avc":
		return "h264"
	case "h265", "hevc":
		return "hevc"
	case "vp8":
		return "vp8"
	case "vp9":
		return "vp9"
	case "av1":
		return "av1"
	default:
		return ""
	}
}

func hardwareEncoderCandidates(codec, platform string) []string {
	table := map[string]map[string][]string{
		"h264": {
			"win32":  {"h264_nvenc", "h264_qsv", "h264_amf"},
			"darwin": {"h264_videotoolbox"},
			"linux":  {"h264_nvenc", "h264_qsv"},
		},
		"hevc": {
			"win32":  {"hevc_nvenc", "hevc_qsv", "hevc_amf"},
			"darwin": {"hevc_videotoolbox"},
			"linux":  {"hevc_nvenc", "hevc_qsv"},
		},
		"av1": {
			"win32": {"av1_nvenc", "av1_qsv", "av1_amf"},
			"linux": {"av1_nvenc", "av1_qsv"},
		},
	}
	if byPlatform, ok := table[codec]; ok {
		return byPlatform[platform]
	}
	return nil
}

func isHardwareEncoderName(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "nvenc") || strings.Contains(n, "qsv") || strings.Contains(n, "_amf") ||
		strings.Contains(n, "videotoolbox") || strings.Contains(n, "vaapi") || strings.Contains(n, "_mfx")
}

func allowedVideoEncoder(codec, encoder string) bool {
	switch codec {
	case "h264":
		return encoder == "libx264" || encoder == "h264_nvenc" || encoder == "h264_qsv" || encoder == "h264_amf" || encoder == "h264_videotoolbox"
	case "hevc":
		return encoder == "libx265" || encoder == "hevc_nvenc" || encoder == "hevc_qsv" || encoder == "hevc_amf" || encoder == "hevc_videotoolbox"
	case "vp8":
		return encoder == "libvpx"
	case "vp9":
		return encoder == "libvpx-vp9"
	case "av1":
		return encoder == "libsvtav1" || encoder == "av1_nvenc" || encoder == "av1_qsv" || encoder == "av1_amf"
	default:
		return false
	}
}

func allowedAudioEncoder(format, encoder string) bool {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "aac":
		return encoder == "aac"
	case "mp3":
		return encoder == "libmp3lame"
	case "ogg":
		return encoder == "libvorbis"
	case "flac":
		return encoder == "flac"
	case "ac3":
		return encoder == "ac3"
	case "eac3":
		return encoder == "eac3"
	case "wav":
		return encoder == "pcm_s16le" || encoder == "pcm_s24le" || encoder == "pcm_f32le"
	default:
		return false
	}
}

type encoderCacheEntry struct {
	available []string
	at        time.Time
}

var (
	exportEncoderMu    sync.Mutex
	exportEncoderCache = map[string]encoderCacheEntry{}
)

const exportEncoderCacheTTL = 10 * time.Minute

func parseEncoderList(out string) []string {
	seen := map[string]bool{}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimLeft(line, " \t"))
		if len(fields) < 2 || len(fields[0]) != 6 {
			continue
		}
		flag := fields[0][0]
		if flag != 'V' && flag != 'A' && flag != 'S' {
			continue
		}
		valid := true
		for _, r := range fields[0][1:] {
			if r != '.' && !(r >= 'A' && r <= 'Z') {
				valid = false
				break
			}
		}
		if !valid || seen[fields[1]] {
			continue
		}
		seen[fields[1]] = true
		names = append(names, fields[1])
	}
	return names
}

func listAllEncoders(ffmpegPath string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-encoders")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseEncoderList(string(out)), nil
}

func smokeTestEncoder(ffmpegPath, encoder string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=black:s=256x144:r=30", "-frames:v", "2",
		"-c:v", encoder, "-pix_fmt", "yuv420p", "-f", "null", "-")
	hideWindow(cmd)
	return cmd.Run() == nil
}

func AvailableExportEncoders(ffmpegPath, codec string) ([]string, error) {
	codec = canonicalVideoCodec(codec)
	if codec == "" {
		return nil, errors.New("unsupported video codec")
	}
	key := ffmpegPath + "|" + codec
	exportEncoderMu.Lock()
	defer exportEncoderMu.Unlock()
	if entry, ok := exportEncoderCache[key]; ok && time.Since(entry.at) < exportEncoderCacheTTL {
		return append([]string(nil), entry.available...), nil
	}
	all, err := listAllEncoders(ffmpegPath)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, name := range all {
		listed[name] = true
	}
	available := make([]string, 0, len(all))
	for _, name := range all {
		if isHardwareEncoderName(name) {
			continue
		}
		available = append(available, name)
	}
	for _, candidate := range hardwareEncoderCandidates(codec, PlatformName()) {
		if listed[candidate] && smokeTestEncoder(ffmpegPath, candidate) {
			available = append(available, candidate)
		}
	}
	exportEncoderCache[key] = encoderCacheEntry{available: append([]string(nil), available...), at: time.Now()}
	return available, nil
}

type exportTailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (b *exportTailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		b.max = 16384
	}
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
	}
	return len(p), nil
}

func (b *exportTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.buf))
}

type ExportSession struct {
	ID         string
	Dir        string
	Format     string
	Codec      string
	Encoder    string
	OutputName string
	Mime       string
	CreatedAt  time.Time

	req        ExportRequest
	ctx        context.Context
	cancel     context.CancelFunc
	ffmpegPath string
	videoPath  string
	audioPath  string
	outputPath string

	mu         sync.Mutex
	state      string
	errMsg     string
	stdin      io.WriteCloser
	videoCmd   *exec.Cmd
	videoDone  chan struct{}
	videoErr   error
	frames     int
	audioBytes int64
	finalPath  string
	closed     bool
	muxDone    chan struct{}
	videoTail  *exportTailBuffer

	frameMu   sync.Mutex
	audioMu   sync.Mutex
	audioFile *os.File
}

const maxExportAudioChunk int64 = 64 << 20

var exportCopyBuffers = sync.Pool{
	New: func() any {
		buf := make([]byte, 1<<20)
		return &buf
	},
}

func copyWithPool(dst io.Writer, src io.Reader, limit int64) (int64, error) {
	buf := exportCopyBuffers.Get().(*[]byte)
	defer exportCopyBuffers.Put(buf)
	return io.CopyBuffer(dst, io.LimitReader(src, limit), *buf)
}

func exportFormatExt(format string) string {
	switch format {
	case "mp4":
		return "mp4"
	case "mov":
		return "mov"
	case "webm":
		return "webm"
	case "mkv":
		return "mkv"
	default:
		return ""
	}
}

func exportFormatMime(format string) string {
	switch format {
	case "mp4":
		return "video/mp4"
	case "mov":
		return "video/quicktime"
	case "webm":
		return "video/webm"
	case "mkv":
		return "video/x-matroska"
	default:
		return "application/octet-stream"
	}
}

func normalizeRateControl(rc string) string {
	switch strings.ToLower(strings.TrimSpace(rc)) {
	case "vbr", "vbr1", "vbr2":
		return "vbr"
	case "cbr":
		return "cbr"
	default:
		return "quality"
	}
}

func normalizeEncodeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "fast":
		return "fast"
	case "smallest":
		return "smallest"
	default:
		return "balanced"
	}
}

func validateExportRequest(req *ExportRequest) (string, error) {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if exportFormatExt(format) == "" {
		return "", fmt.Errorf("unsupported container: %s", req.Format)
	}
	codec := canonicalVideoCodec(req.Codec)
	if codec == "" {
		return "", fmt.Errorf("unsupported video codec: %s", req.Codec)
	}
	switch codec {
	case "h264", "hevc":
		if format == "webm" {
			return "", fmt.Errorf("%s is not supported in WebM", req.Codec)
		}
	case "vp8", "vp9":
		if format != "webm" && format != "mkv" {
			return "", fmt.Errorf("%s is only supported in WebM or MKV", req.Codec)
		}
	}
	if req.Width <= 0 || req.Width%2 != 0 || req.Height <= 0 || req.Height%2 != 0 {
		return "", fmt.Errorf("invalid export size: %dx%d", req.Width, req.Height)
	}
	if !(req.FrameRate > 0) || math.IsNaN(req.FrameRate) || math.IsInf(req.FrameRate, 0) {
		return "", errors.New("invalid frame rate")
	}
	if !allowedVideoEncoder(codec, req.Encoder) {
		return "", fmt.Errorf("encoder %s is not valid for %s", req.Encoder, req.Codec)
	}
	if req.Audio != nil {
		if req.Audio.SampleRate <= 0 || (req.Audio.Channels != 1 && req.Audio.Channels != 2) {
			return "", errors.New("invalid audio parameters")
		}
		if !allowedAudioEncoder(req.Audio.Format, req.Audio.Encoder) {
			return "", fmt.Errorf("audio encoder %s is not valid for %s", req.Audio.Encoder, req.Audio.Format)
		}
	}
	req.Format = format
	req.Codec = codec
	req.RateControl = normalizeRateControl(req.RateControl)
	req.EncodeMode = normalizeEncodeMode(req.EncodeMode)
	switch strings.ToLower(strings.TrimSpace(req.FrameFormat)) {
	case "", "rgba":
		req.FrameFormat = "rgba"
	case "i420", "yuv420p":
		req.FrameFormat = "i420"
	default:
		return "", fmt.Errorf("unsupported frame format: %s", req.FrameFormat)
	}
	return codec, nil
}

func exportFrameSize(req ExportRequest) int64 {
	pixels := int64(req.Width) * int64(req.Height)
	if req.FrameFormat == "i420" {
		return pixels + 2*(pixels/4)
	}
	return pixels * 4
}

func buildVideoEncoderArgs(req ExportRequest, encoder string, qualityCrf int, bitrateKbps int, maxrateKbps int, bufsizeKbps int) ([]string, error) {
	args := []string{"-c:v", encoder}
	rateControl := req.RateControl
	mode := req.EncodeMode
	switch encoder {
	case "libx264", "libx265":
		preset := "medium"
		switch mode {
		case "fast":
			preset = "veryfast"
		case "smallest":
			preset = "slow"
		}
		args = append(args, "-preset", preset)
		if encoder == "libx265" {
			args = append(args, "-x265-params", "log-level=error")
		}
		if rateControl == "quality" {
			args = append(args, "-crf", strconv.Itoa(qualityCrf))
		} else {
			args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", maxrateKbps), "-bufsize", fmt.Sprintf("%dk", bufsizeKbps))
			if rateControl == "cbr" {
				args = append(args, "-minrate", fmt.Sprintf("%dk", bitrateKbps))
			}
		}
	case "libvpx", "libvpx-vp9":
		cpuUsed := 3
		switch mode {
		case "fast":
			cpuUsed = 5
		case "smallest":
			cpuUsed = 1
		}
		args = append(args, "-deadline", "good", "-cpu-used", strconv.Itoa(cpuUsed))
		if encoder == "libvpx-vp9" {
			args = append(args, "-row-mt", "1")
		}
		if rateControl == "quality" {
			args = append(args, "-crf", strconv.Itoa(qualityCrf), "-b:v", "0")
		} else {
			args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps))
			if rateControl == "cbr" {
				args = append(args, "-minrate", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", bitrateKbps))
			} else {
				args = append(args, "-maxrate", fmt.Sprintf("%dk", maxrateKbps))
			}
		}
	case "libsvtav1":
		preset := 6
		switch mode {
		case "fast":
			preset = 8
		case "smallest":
			preset = 4
		}
		args = append(args, "-preset", strconv.Itoa(preset))
		if rateControl == "quality" {
			args = append(args, "-crf", strconv.Itoa(qualityCrf), "-b:v", "0")
		} else {
			args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps))
			if rateControl == "cbr" {
				args = append(args, "-minrate", fmt.Sprintf("%dk", bitrateKbps))
			}
			args = append(args, "-maxrate", fmt.Sprintf("%dk", maxrateKbps))
		}
	default:
		switch {
		case strings.HasSuffix(encoder, "_nvenc"):
			if rateControl == "quality" {
				args = append(args, "-rc", "vbr", "-cq", strconv.Itoa(qualityCrf), "-b:v", "0")
			} else if rateControl == "cbr" {
				args = append(args, "-rc", "cbr", "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", bitrateKbps), "-bufsize", fmt.Sprintf("%dk", bufsizeKbps))
			} else {
				args = append(args, "-rc", "vbr", "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", maxrateKbps), "-bufsize", fmt.Sprintf("%dk", bufsizeKbps))
			}
		case strings.HasSuffix(encoder, "_qsv"):
			if rateControl == "quality" {
				args = append(args, "-global_quality", strconv.Itoa(qualityCrf))
			} else if rateControl == "cbr" {
				args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-minrate", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", bitrateKbps), "-bufsize", fmt.Sprintf("%dk", bufsizeKbps))
			} else {
				args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", maxrateKbps), "-bufsize", fmt.Sprintf("%dk", bufsizeKbps))
			}
		case strings.HasSuffix(encoder, "_amf"):
			if rateControl == "quality" {
				args = append(args, "-rc", "cqp", "-qp_i", strconv.Itoa(qualityCrf), "-qp_p", strconv.Itoa(qualityCrf))
			} else if rateControl == "cbr" {
				args = append(args, "-rc", "cbr", "-b:v", fmt.Sprintf("%dk", bitrateKbps))
			} else {
				args = append(args, "-rc", "vbr_peak", "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", maxrateKbps))
			}
		case strings.HasSuffix(encoder, "_videotoolbox"):
			if rateControl == "quality" {
				args = append(args, "-q:v", strconv.Itoa(clampInt(int(math.Round(req.Quality)), 1, 100)))
			} else {
				args = append(args, "-b:v", fmt.Sprintf("%dk", bitrateKbps), "-maxrate", fmt.Sprintf("%dk", maxrateKbps))
			}
		default:
			return nil, fmt.Errorf("unsupported video encoder: %s", encoder)
		}
	}
	return args, nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func exportQualityCrf(quality float64) int {
	if !(quality > 0) || math.IsNaN(quality) {
		quality = 80
	}
	crf := int(math.Round(51 - quality*0.4))
	return clampInt(crf, 0, 51)
}

func buildVideoArgs(req ExportRequest, videoPath string) ([]string, error) {
	codec := canonicalVideoCodec(req.Codec)
	bitrateKbps := clampInt(int(math.Round(req.Bitrate)), 100, 1000000)
	if req.Bitrate <= 0 {
		bitrateKbps = 5000
	}
	maxrateKbps := clampInt(int(math.Round(req.MaxBitrate)), bitrateKbps, 1000000)
	if req.MaxBitrate <= 0 {
		maxrateKbps = clampInt(int(math.Round(float64(bitrateKbps)*1.5)), bitrateKbps, 1000000)
	}
	bufsizeKbps := clampInt(maxrateKbps*2, bitrateKbps, 2000000)
	crf := exportQualityCrf(req.Quality)
	keyframe := req.KeyframeInterval
	if keyframe <= 0 {
		keyframe = 60
	}
	inputFormat := "rgba"
	if req.FrameFormat == "i420" {
		inputFormat = "yuv420p"
	}
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error", "-nostats",
		"-f", "rawvideo", "-pix_fmt", inputFormat,
		"-s", fmt.Sprintf("%dx%d", req.Width, req.Height),
		"-framerate", strconv.FormatFloat(req.FrameRate, 'f', -1, 64),
		"-i", "pipe:0",
		"-an",
	}
	if req.FrameFormat != "i420" {
		args = append(args, "-vf", "scale=out_color_matrix=bt709:out_range=tv")
	}
	args = append(args, "-g", strconv.Itoa(keyframe))
	encArgs, err := buildVideoEncoderArgs(req, req.Encoder, crf, bitrateKbps, maxrateKbps, bufsizeKbps)
	if err != nil {
		return nil, err
	}
	args = append(args, encArgs...)
	args = append(args, "-pix_fmt", "yuv420p", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-color_range", "tv")
	if codec == "hevc" && (req.Format == "mp4" || req.Format == "mov") {
		args = append(args, "-tag:v", "hvc1")
	}
	if strings.TrimSpace(req.Title) != "" {
		args = append(args, "-metadata", "title="+req.Title)
	}
	args = append(args, videoPath)
	return args, nil
}

func buildMuxArgs(req ExportRequest, videoPath, audioPath, outputPath string, hasAudio bool) []string {
	codec := canonicalVideoCodec(req.Codec)
	args := []string{"-y", "-hide_banner", "-loglevel", "error", "-i", videoPath}
	if hasAudio && req.Audio != nil {
		args = append(args,
			"-f", "f32le",
			"-ar", strconv.Itoa(req.Audio.SampleRate),
			"-ac", strconv.Itoa(req.Audio.Channels),
			"-i", audioPath,
		)
	}
	args = append(args, "-map", "0:v:0")
	if hasAudio && req.Audio != nil {
		args = append(args, "-map", "1:a:0")
	}
	args = append(args, "-c:v", "copy")
	if hasAudio && req.Audio != nil {
		args = append(args, "-c:a", req.Audio.Encoder, "-ar", strconv.Itoa(req.Audio.SampleRate), "-ac", strconv.Itoa(req.Audio.Channels))
		if !strings.HasPrefix(req.Audio.Encoder, "pcm_") && req.Audio.Encoder != "flac" {
			bitrate := clampInt(int(math.Round(req.Audio.Bitrate)), 32, 10000)
			if req.Audio.Bitrate <= 0 {
				bitrate = 192
			}
			args = append(args, "-b:a", fmt.Sprintf("%dk", bitrate))
		}
	}
	if codec == "hevc" && (req.Format == "mp4" || req.Format == "mov") {
		args = append(args, "-tag:v", "hvc1")
	}
	if strings.TrimSpace(req.Title) != "" {
		args = append(args, "-metadata", "title="+req.Title)
	}
	if req.Format == "mp4" || req.Format == "mov" {
		args = append(args, "-movflags", "+faststart")
	}
	if hasAudio && req.Audio != nil {
		args = append(args, "-shortest")
	}
	args = append(args, outputPath)
	return args
}

func runHiddenCommand(ctx context.Context, bin string, args []string, tail *exportTailBuffer) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = 5 * time.Second
	if tail != nil {
		cmd.Stderr = tail
	}
	return cmd.Run()
}

func (m *ExportManager) Create(req ExportRequest) (*ExportSession, error) {
	codec, err := validateExportRequest(&req)
	if err != nil {
		return nil, err
	}
	status := Resolve()
	if !status.Available {
		return nil, errors.New(status.Error)
	}
	available, err := AvailableExportEncoders(status.Path, codec)
	if err != nil {
		return nil, err
	}
	hasEncoder := false
	for _, name := range available {
		if name == req.Encoder {
			hasEncoder = true
			break
		}
	}
	if !hasEncoder {
		return nil, fmt.Errorf("encoder %s is unavailable", req.Encoder)
	}
	if req.Audio != nil {
		hasAudioEncoder := false
		for _, name := range available {
			if name == req.Audio.Encoder {
				hasAudioEncoder = true
				break
			}
		}
		if !hasAudioEncoder {
			return nil, fmt.Errorf("audio encoder %s is unavailable", req.Audio.Encoder)
		}
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(m.root, "export-"+id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ext := exportFormatExt(req.Format)
	videoPath := filepath.Join(dir, "video."+ext)
	audioPath := filepath.Join(dir, "audio.pcm")
	outputPath := filepath.Join(dir, "output."+ext)
	audioFile, err := os.Create(audioPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	tail := &exportTailBuffer{max: 16384}
	args, err := buildVideoArgs(req, videoPath)
	if err != nil {
		cancel()
		_ = audioFile.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	cmd := exec.CommandContext(ctx, status.Path, args...)
	hideWindow(cmd)
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = 5 * time.Second
	cmd.Stderr = tail
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		_ = audioFile.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		cancel()
		_ = audioFile.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	session := &ExportSession{
		ID:         id,
		Dir:        dir,
		Format:     req.Format,
		Codec:      codec,
		Encoder:    req.Encoder,
		OutputName: "export." + ext,
		Mime:       exportFormatMime(req.Format),
		CreatedAt:  time.Now(),
		req:        req,
		ctx:        ctx,
		cancel:     cancel,
		ffmpegPath: status.Path,
		videoPath:  videoPath,
		audioPath:  audioPath,
		outputPath: outputPath,
		state:      "running",
		stdin:      stdin,
		videoCmd:   cmd,
		videoDone:  make(chan struct{}),
		videoTail:  tail,
		audioFile:  audioFile,
	}
	go func() {
		waitErr := cmd.Wait()
		session.mu.Lock()
		session.videoErr = waitErr
		session.mu.Unlock()
		close(session.videoDone)
	}()
	m.mu.Lock()
	m.sessions[id] = session
	m.mu.Unlock()
	return session, nil
}

func (s *ExportSession) Fail(err error) {
	if err == nil {
		return
	}
	s.mu.Lock()
	if s.state == "running" {
		s.state = "failed"
		s.errMsg = err.Error()
	}
	s.mu.Unlock()
}

func (s *ExportSession) WriteFrame(body io.Reader, contentLength int64) (int, error) {
	expected := exportFrameSize(s.req)
	if expected <= 0 {
		return 0, errors.New("invalid export size")
	}
	if contentLength >= 0 && contentLength != expected {
		return 0, fmt.Errorf("frame size mismatch: got %d bytes, want %d", contentLength, expected)
	}
	s.mu.Lock()
	if s.closed || s.state != "running" || s.stdin == nil {
		s.mu.Unlock()
		return 0, errors.New("export session is closed")
	}
	stdin := s.stdin
	s.mu.Unlock()

	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	n, err := copyWithPool(stdin, body, expected)
	if err != nil {
		s.cancel()
		return int(n), fmt.Errorf("write video frame failed: %w", err)
	}
	if n != expected {
		s.cancel()
		return int(n), fmt.Errorf("incomplete video frame: got %d bytes, want %d", n, expected)
	}
	s.mu.Lock()
	s.frames++
	s.mu.Unlock()
	return int(n), nil
}

func (s *ExportSession) WriteAudio(body io.Reader) (int64, error) {
	s.mu.Lock()
	if s.closed || s.state != "running" {
		s.mu.Unlock()
		return 0, errors.New("export session is closed")
	}
	s.mu.Unlock()

	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	if s.audioFile == nil {
		return 0, errors.New("audio input is closed")
	}
	n, err := copyWithPool(s.audioFile, body, maxExportAudioChunk)
	if err != nil {
		s.cancel()
		return n, fmt.Errorf("write audio failed: %w", err)
	}
	s.mu.Lock()
	s.audioBytes += n
	s.mu.Unlock()
	return n, nil
}

func (s *ExportSession) closeVideoInput() {
	s.mu.Lock()
	stdin := s.stdin
	s.stdin = nil
	s.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
}

func (s *ExportSession) finishError(err error) error {
	s.mu.Lock()
	if s.state == "running" {
		s.state = "failed"
		s.errMsg = err.Error()
	}
	s.mu.Unlock()
	return err
}

func (s *ExportSession) stderrTail() string {
	if s.videoTail == nil {
		return ""
	}
	return s.videoTail.String()
}

func (s *ExportSession) Finish(ctx context.Context) error {
	s.mu.Lock()
	if s.state == "finished" {
		s.mu.Unlock()
		return nil
	}
	if s.state != "running" {
		msg := s.errMsg
		state := s.state
		s.mu.Unlock()
		if state == "canceled" {
			return errors.New("export canceled")
		}
		if msg == "" {
			msg = "export session is unavailable"
		}
		return errors.New(msg)
	}
	s.mu.Unlock()

	s.closeVideoInput()
	select {
	case <-s.videoDone:
	case <-ctx.Done():
		s.Cancel()
		return ctx.Err()
	case <-s.ctx.Done():
		return errors.New("export canceled")
	}
	s.mu.Lock()
	videoErr := s.videoErr
	frames := s.frames
	audioBytes := s.audioBytes
	state := s.state
	s.mu.Unlock()
	if state == "canceled" {
		return errors.New("export canceled")
	}
	if videoErr != nil {
		detail := s.stderrTail()
		if detail == "" {
			detail = videoErr.Error()
		}
		return s.finishError(fmt.Errorf("video encode failed: %s", detail))
	}
	if frames == 0 {
		return s.finishError(errors.New("no video frames received"))
	}

	s.audioMu.Lock()
	if s.audioFile != nil {
		if closeErr := s.audioFile.Close(); closeErr != nil {
			s.audioMu.Unlock()
			return s.finishError(fmt.Errorf("close audio file failed: %w", closeErr))
		}
		s.audioFile = nil
	}
	s.audioMu.Unlock()

	s.mu.Lock()
	muxDone := make(chan struct{})
	s.muxDone = muxDone
	s.mu.Unlock()
	defer close(muxDone)

	hasAudio := audioBytes > 0 && s.req.Audio != nil
	muxArgs := buildMuxArgs(s.req, s.videoPath, s.audioPath, s.outputPath, hasAudio)
	muxTail := &exportTailBuffer{max: 16384}
	if err := runHiddenCommand(s.ctx, s.ffmpegPath, muxArgs, muxTail); err != nil {
		if s.ctx.Err() != nil {
			return s.finishError(errors.New("export canceled"))
		}
		detail := muxTail.String()
		if detail == "" {
			detail = err.Error()
		} else {
			detail = detail + " (" + err.Error() + ")"
		}
		return s.finishError(fmt.Errorf("mux failed: %s", detail))
	}
	s.mu.Lock()
	if s.state == "canceled" {
		s.mu.Unlock()
		return errors.New("export canceled")
	}
	s.finalPath = s.outputPath
	s.state = "finished"
	s.mu.Unlock()
	return nil
}

func (s *ExportSession) OutputFile() (path, name, mime string, size int64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != "finished" || s.finalPath == "" {
		return "", "", "", 0, false
	}
	info, err := os.Stat(s.finalPath)
	if err != nil || info.IsDir() {
		return "", "", "", 0, false
	}
	return s.finalPath, s.OutputName, s.Mime, info.Size(), true
}

func (s *ExportSession) Frames() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frames
}

func (s *ExportSession) CurrentOutputBytes() int64 {
	info, err := os.Stat(s.videoPath)
	if err != nil || info.IsDir() {
		return 0
	}
	return info.Size()
}

func (s *ExportSession) Cancel() {
	s.mu.Lock()
	wasClosed := s.closed
	if !wasClosed {
		s.closed = true
		if s.state == "running" || s.state == "finished" {
			s.state = "canceled"
		}
	}
	stdin := s.stdin
	s.stdin = nil
	s.mu.Unlock()
	s.cancel()
	if stdin != nil {
		_ = stdin.Close()
	}
	s.audioMu.Lock()
	if s.audioFile != nil {
		_ = s.audioFile.Close()
		s.audioFile = nil
	}
	s.audioMu.Unlock()
}

func (s *ExportSession) cleanupAfterCancel() {
	select {
	case <-s.videoDone:
	case <-time.After(5 * time.Second):
	}
	s.mu.Lock()
	muxDone := s.muxDone
	s.mu.Unlock()
	if muxDone != nil {
		select {
		case <-muxDone:
		case <-time.After(5 * time.Second):
		}
	}
	for i := 0; i < 5; i++ {
		if err := os.RemoveAll(s.Dir); err == nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

type ExportManager struct {
	root string

	mu       sync.Mutex
	sessions map[string]*ExportSession
	closed   bool
	stopCh   chan struct{}
	once     sync.Once
}

func NewExportManager(root string) *ExportManager {
	m := &ExportManager{
		root:     root,
		sessions: map[string]*ExportSession{},
		stopCh:   make(chan struct{}),
	}
	go m.sweepLoop()
	return m
}

var (
	defaultExportManagerOnce sync.Once
	defaultExportManager     *ExportManager
)

func DefaultExportManager() *ExportManager {
	defaultExportManagerOnce.Do(func() {
		defaultExportManager = NewExportManager(config.VideoJobsDir())
	})
	return defaultExportManager
}

func (m *ExportManager) Get(id string) (*ExportSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	return s, ok
}

func (m *ExportManager) Drop(id string) bool {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if !ok {
		return false
	}
	s.Cancel()
	go s.cleanupAfterCancel()
	return true
}

func (m *ExportManager) sweepLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.sweep()
		}
	}
}

func (m *ExportManager) sweep() {
	const ttl = 30 * time.Minute
	now := time.Now()
	m.mu.Lock()
	var stale []*ExportSession
	for id, s := range m.sessions {
		if now.Sub(s.CreatedAt) > ttl {
			delete(m.sessions, id)
			stale = append(stale, s)
		}
	}
	live := make(map[string]bool, len(m.sessions))
	for id := range m.sessions {
		live["export-"+id] = true
	}
	m.mu.Unlock()
	for _, s := range stale {
		s.Cancel()
		go s.cleanupAfterCancel()
	}
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "export-") || live[name] {
			continue
		}
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) <= ttl {
			continue
		}
		_ = os.RemoveAll(filepath.Join(m.root, name))
	}
}

func (m *ExportManager) Close() {
	m.once.Do(func() {
		close(m.stopCh)
		m.mu.Lock()
		m.closed = true
		sessions := make([]*ExportSession, 0, len(m.sessions))
		for id, s := range m.sessions {
			sessions = append(sessions, s)
			delete(m.sessions, id)
		}
		m.mu.Unlock()
		for _, s := range sessions {
			s.Cancel()
		}
		for _, s := range sessions {
			s.cleanupAfterCancel()
		}
	})
}
