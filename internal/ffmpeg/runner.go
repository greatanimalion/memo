package ffmpeg

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var supportedOps = map[string]bool{
	"transcode":     true,
	"proxy":         true,
	"extract-audio": true,
	"encode-audio":  true,
	"stabilize":     true,
	"extract-range": true,
	"extract-frame": true,
	"convert-audio": true,
}

// IsSupportedOp 报告 op 是否受支持。
func IsSupportedOp(op string) bool { return supportedOps[op] }

type jobStep struct {
	args []string
}

type jobSpec struct {
	steps      []jobStep
	outputName string
	mime       string
}

var (
	durationRe = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)
)

func pString(params map[string]any, key, def string) string {
	if v, ok := params[key]; ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return def
}

func pFloat(params map[string]any, key string, def float64) float64 {
	switch v := params[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case string:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func pInt(params map[string]any, key string, def int) int {
	switch v := params[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func pBool(params map[string]any, key string, def bool) bool {
	if v, ok := params[key].(bool); ok {
		return v
	}
	return def
}

// buildSpec 把作业参数翻译成 ffmpeg 调用步骤。
func buildSpec(j *Job) (jobSpec, error) {
	input := j.InputPath
	out := func(name string) string { return filepath.Join(j.Dir, name) }
	p := j.Params

	switch j.Op {
	case "transcode":
		container := pString(p, "container", "mp4")
		videoCodec := pString(p, "videoCodec", "libx264")
		videoBitrate := pString(p, "videoBitrate", "5M")
		audioCodec := pString(p, "audioCodec", "aac")
		audioBitrate := pString(p, "audioBitrate", "192k")

		outputName := "output." + container
		args := []string{"-y", "-i", input, "-c:v", videoCodec, "-b:v", videoBitrate}
		if pBool(p, "rowMt", false) {
			args = append(args, "-row-mt", "1")
		}
		args = append(args, "-c:a", audioCodec, "-b:a", audioBitrate, out(outputName))
		return jobSpec{
			steps:      []jobStep{{args: args}},
			outputName: outputName,
			mime:       containerMime(container),
		}, nil

	case "proxy":
		scale := pFloat(p, "scale", 1)
		maxWidth := pInt(p, "maxWidth", 0)
		maxHeight := pInt(p, "maxHeight", 0)
		preset := pString(p, "preset", "veryfast")
		crf := pInt(p, "crf", 23)
		audioBitrate := pInt(p, "audioBitrate", 128)

		var filter string
		if maxWidth > 0 && maxHeight > 0 {
			filter = fmt.Sprintf(
				"scale='min(%d,iw*%g)':'min(%d,ih*%g)':force_original_aspect_ratio=decrease",
				maxWidth, scale, maxHeight, scale,
			)
		} else {
			filter = fmt.Sprintf("scale=iw*%g:ih*%g", scale, scale)
		}
		filter += ",pad=ceil(iw/2)*2:ceil(ih/2)*2"

		args := []string{
			"-y", "-i", input,
			"-vf", filter,
			"-c:v", "libx264",
			"-preset", preset,
			"-crf", strconv.Itoa(crf),
			"-force_key_frames", "expr:gte(t,n_forced*1)",
			"-c:a", "aac",
			"-b:a", fmt.Sprintf("%dk", audioBitrate),
			"-movflags", "+faststart",
			out("proxy.mp4"),
		}
		return jobSpec{steps: []jobStep{{args: args}}, outputName: "proxy.mp4", mime: "video/mp4"}, nil

	case "extract-audio":
		channels := pInt(p, "channels", 2)
		sampleRate := pInt(p, "sampleRate", 48000)
		args := []string{"-y", "-i", input}
		if _, ok := p["streamIndex"]; ok && p["streamIndex"] != nil {
			args = append(args, "-map", fmt.Sprintf("0:a:%d", pInt(p, "streamIndex", 0)))
		} else {
			args = append(args, "-vn")
		}
		args = append(args,
			"-acodec", "pcm_f32le",
			"-ar", strconv.Itoa(sampleRate),
			"-ac", strconv.Itoa(channels),
			out("audio.wav"),
		)
		return jobSpec{steps: []jobStep{{args: args}}, outputName: "audio.wav", mime: "audio/wav"}, nil

	case "encode-audio":
		codec := pString(p, "codec", "ac3")
		channels := pInt(p, "channels", 2)
		bitrate := pInt(p, "bitrateKbps", 192)
		sampleRate := pInt(p, "sampleRate", 48000)
		dialnorm := pInt(p, "dialnorm", -27)
		muxer := pString(p, "muxer", codec)
		ext := pString(p, "extension", "")
		if ext == "" {
			ext = codec
			if codec == "eac3" {
				ext = "ec3"
			}
		}

		outputName := "audio." + ext
		args := []string{"-y", "-i", input, "-vn"}
		if channels > 2 {
			args = append(args, "-af", "channelmap=map=0|1|2|3|4|5:channel_layout=5.1(side)")
		}
		args = append(args,
			"-c:a", codec,
			"-b:a", fmt.Sprintf("%dk", bitrate),
			"-ar", strconv.Itoa(sampleRate),
			"-dialnorm", strconv.Itoa(dialnorm),
			"-f", muxer,
			out(outputName),
		)
		return jobSpec{steps: []jobStep{{args: args}}, outputName: outputName, mime: dolbyMime(codec)}, nil

	case "stabilize":
		shakiness := pInt(p, "shakiness", 5)
		accuracy := pInt(p, "accuracy", 15)
		smoothing := pInt(p, "smoothing", 10)
		zoom := pInt(p, "zoom", 0)
		startTime := pFloat(p, "startTime", 0)
		duration := pFloat(p, "duration", 0)
		trf := filepath.Join(j.Dir, "transforms.trf")

		common := []string{"-y"}
		if startTime > 0 {
			common = append(common, "-ss", strconv.FormatFloat(startTime, 'f', -1, 64))
		}
		common = append(common, "-i", input)
		if duration > 0 {
			common = append(common, "-t", strconv.FormatFloat(duration, 'f', -1, 64))
		}

		detect := append([]string{}, common...)
		detect = append(detect,
			"-an",
			"-vf", fmt.Sprintf("vidstabdetect=shakiness=%d:accuracy=%d:result=%s", shakiness, accuracy, trf),
			"-f", "null", "-",
		)
		transform := append([]string{}, common...)
		transform = append(transform,
			"-vf", fmt.Sprintf("vidstabtransform=input=%s:smoothing=%d:zoom=%d:interpol=bicubic", trf, smoothing, zoom),
			"-preset", "slow",
			"-crf", "15",
			"-c:a", "copy",
			out("stabilized.mp4"),
		)
		return jobSpec{
			steps:      []jobStep{{args: detect}, {args: transform}},
			outputName: "stabilized.mp4",
			mime:       "video/mp4",
		}, nil

	case "extract-range":
		startTime := pFloat(p, "startTime", 0)
		duration := pFloat(p, "duration", 0)
		args := []string{"-y"}
		if startTime > 0 {
			args = append(args, "-ss", strconv.FormatFloat(startTime, 'f', -1, 64))
		}
		args = append(args, "-i", input)
		if duration > 0 {
			args = append(args, "-t", strconv.FormatFloat(duration, 'f', -1, 64))
		}
		args = append(args,
			"-c:v", "libx264",
			"-preset", "fast",
			"-c:a", "aac",
			"-movflags", "+faststart",
			out("output.mp4"),
		)
		return jobSpec{steps: []jobStep{{args: args}}, outputName: "output.mp4", mime: "video/mp4"}, nil

	case "extract-frame":
		timestamp := pFloat(p, "timestamp", 0)
		format := pString(p, "format", "jpg")
		if format != "png" {
			format = "jpg"
		}
		outputName := "frame." + format
		args := []string{
			"-y",
			"-ss", strconv.FormatFloat(timestamp, 'f', -1, 64),
			"-i", input,
			"-vframes", "1",
			"-q:v", "2",
			out(outputName),
		}
		mime := "image/jpeg"
		if format == "png" {
			mime = "image/png"
		}
		return jobSpec{steps: []jobStep{{args: args}}, outputName: outputName, mime: mime}, nil

	case "convert-audio":
		format := pString(p, "format", "mp3")
		var codec string
		switch format {
		case "wav":
			codec = "pcm_s16le"
		case "aac":
			codec = "aac"
		case "ogg":
			codec = "libvorbis"
		default:
			format = "mp3"
			codec = "libmp3lame"
		}
		outputName := "output." + format
		args := []string{"-y", "-i", input, "-vn", "-c:a", codec}
		if bitrate := pString(p, "bitrate", ""); bitrate != "" {
			args = append(args, "-b:a", bitrate)
		}
		if sampleRate := pInt(p, "sampleRate", 0); sampleRate > 0 {
			args = append(args, "-ar", strconv.Itoa(sampleRate))
		}
		if channels := pInt(p, "channels", 0); channels > 0 {
			args = append(args, "-ac", strconv.Itoa(channels))
		}
		args = append(args, out(outputName))
		return jobSpec{
			steps:      []jobStep{{args: args}},
			outputName: outputName,
			mime:       audioContainerMime(format),
		}, nil
	}

	return jobSpec{}, fmt.Errorf("unsupported op: %s", j.Op)
}

func containerMime(container string) string {
	switch container {
	case "webm":
		return "video/webm"
	case "mov":
		return "video/quicktime"
	default:
		return "video/mp4"
	}
}

func dolbyMime(codec string) string {
	if codec == "eac3" {
		return "audio/eac3"
	}
	return "audio/ac3"
}

func audioContainerMime(format string) string {
	switch format {
	case "wav":
		return "audio/wav"
	case "aac":
		return "audio/aac"
	case "ogg":
		return "audio/ogg"
	default:
		return "audio/mpeg"
	}
}

func (m *Manager) runJob(j *Job) {
	status := Resolve()
	if !status.Available {
		j.finish(JobFailed, status.Error, nil)
		return
	}

	spec, err := buildSpec(j)
	if err != nil {
		j.finish(JobFailed, err.Error(), nil)
		return
	}

	j.mu.Lock()
	j.OutputName = spec.outputName
	j.Mime = spec.mime
	j.OutputPath = filepath.Join(j.Dir, spec.outputName)
	j.mu.Unlock()

	j.setRunning()
	j.setProgress(1)

	for index, step := range spec.steps {
		if j.isCanceled() {
			j.finish(JobCanceled, "已取消", nil)
			return
		}
		if err := m.execStep(j, status.Path, step.args, index, len(spec.steps)); err != nil {
			if j.isCanceled() || j.ctx.Err() != nil {
				j.finish(JobCanceled, "已取消", nil)
				return
			}
			message := strings.TrimSpace(j.logTail(6))
			if message == "" {
				message = err.Error()
			}
			j.finish(JobFailed, message, nil)
			return
		}
	}

	j.finish(JobCompleted, "", nil)
}

func (m *Manager) execStep(j *Job, bin string, args []string, index, total int) error {
	full := append([]string{"-hide_banner", "-nostats", "-progress", "pipe:1"}, args...)
	cmd := exec.CommandContext(j.ctx, bin, full...)
	hideWindow(cmd)
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = 5 * time.Second

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		j.readProgress(stdout, index, total)
	}()
	go func() {
		defer wg.Done()
		j.readStderr(stderr)
	}()

	err = cmd.Wait()
	wg.Wait()
	return err
}

func (j *Job) readProgress(r io.Reader, index, total int) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		var raw string
		switch {
		case strings.HasPrefix(line, "out_time_us="):
			raw = strings.TrimPrefix(line, "out_time_us=")
		case strings.HasPrefix(line, "out_time_ms="):
			// ffmpeg 的 out_time_ms 实际也是微秒（历史遗留命名）。
			raw = strings.TrimPrefix(line, "out_time_ms=")
		default:
			continue
		}
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			continue
		}
		j.mu.Lock()
		duration := j.duration
		j.mu.Unlock()
		if duration <= 0 {
			continue
		}
		fraction := float64(value) / float64(duration)
		if fraction < 0 {
			fraction = 0
		}
		if fraction > 1 {
			fraction = 1
		}
		progress := (float64(index) + fraction) / float64(total) * 100
		if progress > 99.5 {
			progress = 99.5
		}
		j.setProgress(progress)
	}
}

func (j *Job) readStderr(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		j.addLog(line)
		if match := durationRe.FindStringSubmatch(line); match != nil {
			hours, _ := strconv.Atoi(match[1])
			minutes, _ := strconv.Atoi(match[2])
			seconds, _ := strconv.ParseFloat(match[3], 64)
			total := (float64(hours*3600+minutes*60) + seconds) * 1e6
			j.setDuration(int64(total))
		}
	}
}
