package ffmpeg

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

// StreamInfo 是探测到的单个媒体流。
type StreamInfo struct {
	Index         int    `json:"index"`
	Type          string `json:"type"`
	Codec         string `json:"codec"`
	SampleRate    int    `json:"sampleRate"`
	Channels      int    `json:"channels"`
	ChannelLayout string `json:"channelLayout,omitempty"`
	Language      string `json:"language,omitempty"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
}

// ProbeResult 是媒体探测结果。
type ProbeResult struct {
	Duration         float64      `json:"duration"`
	Width            int          `json:"width"`
	Height           int          `json:"height"`
	HasVideo         bool         `json:"hasVideo"`
	HasAudio         bool         `json:"hasAudio"`
	Streams          []StreamInfo `json:"streams"`
	AudioStreams     []StreamInfo `json:"audioStreams"`
	AudioStreamCount int          `json:"audioStreamCount"`
}

var (
	fallbackAudioRe    = regexp.MustCompile(`Stream #\d+:(\d+).*?: Audio: ([A-Za-z0-9_]+)`)
	fallbackSampleRate = regexp.MustCompile(`(\d+) Hz`)
	fallbackChannels   = regexp.MustCompile(`(mono|stereo|5\.1|7\.1|(\d+) channels)`)
	fallbackVideoRe    = regexp.MustCompile(`Stream #\d+:(\d+).*?: Video: ([A-Za-z0-9_]+)`)
	fallbackSizeRe     = regexp.MustCompile(`(\d{2,5})x(\d{2,5})`)
)

// ProbeFile 优先使用 ffprobe，缺失时回退解析 ffmpeg 的 stderr。
func ProbeFile(input string) (ProbeResult, error) {
	status := Resolve()
	if !status.Available {
		return ProbeResult{}, errors.New(status.Error)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if status.FFprobe != "" {
		if result, err := probeWithFFprobe(ctx, status.FFprobe, input); err == nil {
			return result, nil
		}
	}
	return probeWithFFmpeg(ctx, status.Path, input)
}

type ffprobeStream struct {
	Index         int    `json:"index"`
	CodecType     string `json:"codec_type"`
	CodecName     string `json:"codec_name"`
	SampleRate    string `json:"sample_rate"`
	Channels      int    `json:"channels"`
	ChannelLayout string `json:"channel_layout"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Tags          struct {
		Language string `json:"language"`
	} `json:"tags"`
}

type ffprobeDoc struct {
	Streams []ffprobeStream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func probeWithFFprobe(ctx context.Context, ffprobePath, input string) (ProbeResult, error) {
	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		input,
	)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ProbeResult{}, err
	}

	var doc ffprobeDoc
	if err := json.Unmarshal(out, &doc); err != nil {
		return ProbeResult{}, err
	}

	result := ProbeResult{Streams: []StreamInfo{}, AudioStreams: []StreamInfo{}}
	if duration, err := strconv.ParseFloat(doc.Format.Duration, 64); err == nil {
		result.Duration = duration
	}

	for _, stream := range doc.Streams {
		info := StreamInfo{
			Index:         stream.Index,
			Type:          stream.CodecType,
			Codec:         stream.CodecName,
			Channels:      stream.Channels,
			ChannelLayout: stream.ChannelLayout,
			Language:      stream.Tags.Language,
			Width:         stream.Width,
			Height:        stream.Height,
		}
		if stream.SampleRate != "" {
			info.SampleRate, _ = strconv.Atoi(stream.SampleRate)
		}
		result.Streams = append(result.Streams, info)

		switch stream.CodecType {
		case "video":
			if !result.HasVideo {
				result.HasVideo = true
				result.Width = stream.Width
				result.Height = stream.Height
			}
		case "audio":
			result.HasAudio = true
			result.AudioStreams = append(result.AudioStreams, info)
		}
	}
	result.AudioStreamCount = len(result.AudioStreams)
	return result, nil
}

func probeWithFFmpeg(ctx context.Context, ffmpegPath, input string) (ProbeResult, error) {
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-i", input)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput() // ffmpeg 不指定输出时会以非零码退出

	text := string(out)
	result := ProbeResult{Streams: []StreamInfo{}, AudioStreams: []StreamInfo{}}

	if match := durationRe.FindStringSubmatch(text); match != nil {
		hours, _ := strconv.Atoi(match[1])
		minutes, _ := strconv.Atoi(match[2])
		seconds, _ := strconv.ParseFloat(match[3], 64)
		result.Duration = float64(hours*3600+minutes*60) + seconds
	}

	if match := fallbackVideoRe.FindStringSubmatch(text); match != nil {
		index, _ := strconv.Atoi(match[1])
		info := StreamInfo{Index: index, Type: "video", Codec: match[2]}
		if size := fallbackSizeRe.FindStringSubmatch(text); size != nil {
			info.Width, _ = strconv.Atoi(size[1])
			info.Height, _ = strconv.Atoi(size[2])
			result.Width, result.Height = info.Width, info.Height
		}
		result.Streams = append(result.Streams, info)
		result.HasVideo = true
	}

	for _, match := range fallbackAudioRe.FindAllStringSubmatch(text, -1) {
		index, _ := strconv.Atoi(match[1])
		info := StreamInfo{Index: index, Type: "audio", Codec: match[2], Channels: 2, ChannelLayout: "stereo"}

		line := match[0]
		if rate := fallbackSampleRate.FindStringSubmatch(line); rate != nil {
			info.SampleRate, _ = strconv.Atoi(rate[1])
		}
		if channels := fallbackChannels.FindStringSubmatch(line); channels != nil {
			info.ChannelLayout = channels[1]
			switch channels[1] {
			case "mono":
				info.Channels = 1
			case "stereo":
				info.Channels = 2
			case "5.1":
				info.Channels = 6
			case "7.1":
				info.Channels = 8
			default:
				if channels[2] != "" {
					info.Channels, _ = strconv.Atoi(channels[2])
				}
			}
		}

		result.Streams = append(result.Streams, info)
		result.AudioStreams = append(result.AudioStreams, info)
		result.HasAudio = true
	}
	result.AudioStreamCount = len(result.AudioStreams)
	return result, nil
}
