package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"memo/internal/config"
	"memo/internal/ffmpeg"
	"memo/internal/response"
)

const maxFFmpegUpload int64 = 8 << 30 // 8 GiB

func registerFFmpegRoutes(api chi.Router) {
	api.Route("/ffmpeg", func(r chi.Router) {
		r.Get("/status", ffmpegStatus)
		r.Put("/config", saveFFmpegConfig)
		r.Post("/test", testFFmpeg)
		r.Post("/probe", probeFFmpeg)
		r.Post("/jobs", createFFmpegJob)
		r.Get("/jobs/{id}", ffmpegJobStatus)
		r.Get("/jobs/{id}/output", ffmpegJobOutput)
		r.Delete("/jobs/{id}", deleteFFmpegJob)
		r.Get("/export/encoders", ffmpegExportEncoders)
		r.Post("/export", createFFmpegExport)
		r.Post("/export/{id}/frames", ffmpegExportFrame)
		r.Post("/export/{id}/audio", ffmpegExportAudio)
		r.Post("/export/{id}/finish", finishFFmpegExport)
		r.Get("/export/{id}/output", ffmpegExportOutput)
		r.Delete("/export/{id}", deleteFFmpegExport)
	})
}

func ffmpegStatus(w http.ResponseWriter, r *http.Request) {
	response.Success(w, ffmpeg.Resolve(), "")
}

func saveFFmpegConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		response.Fail(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	path := ffmpeg.NormalizePath(body.Path)
	if path != "" {
		status := ffmpeg.CheckPath(path)
		if !status.Available {
			response.Fail(w, http.StatusBadRequest, "无法使用该 ffmpeg："+status.Error)
			return
		}
		path = status.Path
	}

	if err := config.SaveFFmpegSettings(config.FFmpegSettings{Path: path}); err != nil {
		response.Fail(w, http.StatusInternalServerError, "保存设置失败："+err.Error())
		return
	}
	response.Success(w, ffmpeg.Resolve(), "已保存")
}

func testFFmpeg(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		response.Fail(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	status := ffmpeg.CheckPath(body.Path)
	if !status.Available {
		response.Fail(w, http.StatusBadRequest, "无法使用该 ffmpeg："+status.Error)
		return
	}
	response.Success(w, status, "可用")
}

const maxFFmpegFormField = 1 << 20 // 表单字段（op/params）上限 1 MiB

// ffmpegUpload 是流式解析 multipart 后的结果：普通字段 + 已落盘的输入文件。
type ffmpegUpload struct {
	Values   map[string]string
	TempPath string
	Ext      string
	Size     int64
}

// safeExt 只接受形如 ".mp4" 的短扩展名，避免客户端文件名影响落盘路径。
func safeExt(name string) string {
	ext := filepath.Ext(name)
	if len(ext) < 2 || len(ext) > 10 {
		return ".bin"
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return ".bin"
		}
	}
	return ext
}

// readFFmpegUpload 用 MultipartReader 把输入文件直接流式落到 dir，
// 避免大视频被 ParseMultipartForm 先写入系统临时目录再复制。
func readFFmpegUpload(w http.ResponseWriter, r *http.Request, dir string) (*ffmpegUpload, bool) {
	if r.ContentLength > maxFFmpegUpload {
		response.Fail(w, http.StatusRequestEntityTooLarge, "文件过大")
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFFmpegUpload)

	reader, err := r.MultipartReader()
	if err != nil {
		response.Fail(w, http.StatusBadRequest, "解析上传内容失败："+err.Error())
		return nil, false
	}

	upload := &ffmpegUpload{Values: map[string]string{}}
	var temp *os.File
	fail := func(message string) (*ffmpegUpload, bool) {
		if temp != nil {
			_ = temp.Close()
		}
		if upload.TempPath != "" {
			_ = os.Remove(upload.TempPath)
		}
		response.Fail(w, http.StatusBadRequest, message)
		return nil, false
	}

	for {
		part, nextErr := reader.NextPart()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return fail("解析上传内容失败：" + nextErr.Error())
		}

		name := part.FormName()
		switch name {
		case "op", "params":
			data, readErr := io.ReadAll(io.LimitReader(part, maxFFmpegFormField+1))
			_ = part.Close()
			if readErr != nil {
				return fail("解析上传内容失败：" + readErr.Error())
			}
			if len(data) > maxFFmpegFormField {
				return fail("表单字段过大")
			}
			upload.Values[name] = string(data)
		case "input":
			if temp != nil {
				_ = part.Close()
				continue
			}
			ext := safeExt(part.FileName())
			temp, nextErr = os.CreateTemp(dir, "upload-*")
			if nextErr != nil {
				_ = part.Close()
				return fail("创建临时文件失败：" + nextErr.Error())
			}
			size, copyErr := io.Copy(temp, part)
			_ = part.Close()
			if copyErr != nil {
				return fail("保存上传文件失败：" + copyErr.Error())
			}
			upload.TempPath = temp.Name()
			upload.Ext = ext
			upload.Size = size
		default:
			_ = part.Close()
		}
	}

	if temp != nil {
		if closeErr := temp.Close(); closeErr != nil {
			return fail("保存上传文件失败：" + closeErr.Error())
		}
		temp = nil
	}
	if upload.TempPath == "" {
		return fail("缺少 input 文件")
	}
	return upload, true
}

func createFFmpegJob(w http.ResponseWriter, r *http.Request) {
	if err := os.MkdirAll(config.VideoJobsDir(), 0o755); err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	upload, ok := readFFmpegUpload(w, r, config.VideoJobsDir())
	if !ok {
		return
	}
	defer func() {
		if upload.TempPath != "" {
			_ = os.Remove(upload.TempPath)
		}
	}()

	op := strings.TrimSpace(upload.Values["op"])
	if !ffmpeg.IsSupportedOp(op) {
		response.Fail(w, http.StatusBadRequest, "不支持的 op："+op)
		return
	}

	params := map[string]any{}
	if raw := strings.TrimSpace(upload.Values["params"]); raw != "" {
		if err := json.Unmarshal([]byte(raw), &params); err != nil {
			response.Fail(w, http.StatusBadRequest, "params 不是合法 JSON")
			return
		}
	}

	manager := ffmpeg.DefaultManager()
	job, err := manager.Create(op, params)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}

	inputPath := filepath.Join(job.Dir, "input"+upload.Ext)
	if err := os.Rename(upload.TempPath, inputPath); err != nil {
		manager.Drop(job.ID)
		response.Fail(w, http.StatusInternalServerError, "保存上传文件失败："+err.Error())
		return
	}
	upload.TempPath = ""

	job.InputPath = inputPath
	manager.Start(job)

	response.Success(w, map[string]any{"jobId": job.ID}, "")
}

func ffmpegJobStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	snapshot, ok := ffmpeg.DefaultManager().Get(id)
	if !ok {
		response.Fail(w, http.StatusNotFound, "作业不存在")
		return
	}
	response.Success(w, snapshot, "")
}

func ffmpegJobOutput(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	path, name, mime, state, err := ffmpeg.DefaultManager().OutputFile(id)
	if err != nil {
		response.Fail(w, http.StatusNotFound, "作业不存在")
		return
	}
	if state != ffmpeg.JobCompleted || path == "" {
		response.Fail(w, http.StatusConflict, "作业尚未完成")
		return
	}
	if _, err := os.Stat(path); err != nil {
		response.Fail(w, http.StatusNotFound, "产物已不存在")
		return
	}

	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, path)
}

func deleteFFmpegJob(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !ffmpeg.DefaultManager().Drop(id) {
		response.Fail(w, http.StatusNotFound, "作业不存在")
		return
	}
	response.Success(w, nil, "已删除")
}

func probeFFmpeg(w http.ResponseWriter, r *http.Request) {
	if err := os.MkdirAll(config.VideoJobsDir(), 0o755); err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	dir, err := os.MkdirTemp(config.VideoJobsDir(), "probe-")
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.RemoveAll(dir)

	upload, ok := readFFmpegUpload(w, r, dir)
	if !ok {
		return
	}

	result, err := ffmpeg.ProbeFile(upload.TempPath)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "探测失败："+err.Error())
		return
	}
	response.Success(w, result, "")
}

func ffmpegExportEncoders(w http.ResponseWriter, r *http.Request) {
	codec := strings.TrimSpace(r.URL.Query().Get("codec"))
	status := ffmpeg.Resolve()
	if !status.Available {
		response.Fail(w, http.StatusServiceUnavailable, status.Error)
		return
	}
	available, err := ffmpeg.AvailableExportEncoders(status.Path, codec)
	if err != nil {
		response.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	response.Success(w, map[string]any{
		"platform":  ffmpeg.PlatformName(),
		"codec":     codec,
		"available": available,
	}, "")
}

func createFFmpegExport(w http.ResponseWriter, r *http.Request) {
	var req ffmpeg.ExportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		response.Fail(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	session, err := ffmpeg.DefaultExportManager().Create(req)
	if err != nil {
		response.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	response.Success(w, map[string]any{"id": session.ID}, "")
}

func ffmpegExportFrame(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	session, ok := ffmpeg.DefaultExportManager().Get(id)
	if !ok {
		response.Fail(w, http.StatusNotFound, "导出会话不存在")
		return
	}
	n, err := session.WriteFrame(r.Body, r.ContentLength)
	if err != nil {
		session.Fail(err)
		response.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	response.Success(w, map[string]any{"frames": session.Frames(), "bytes": n, "outputBytes": session.CurrentOutputBytes()}, "")
}

func ffmpegExportAudio(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	session, ok := ffmpeg.DefaultExportManager().Get(id)
	if !ok {
		response.Fail(w, http.StatusNotFound, "导出会话不存在")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	n, err := session.WriteAudio(r.Body)
	if err != nil {
		session.Fail(err)
		response.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	response.Success(w, map[string]any{"bytes": n}, "")
}

func finishFFmpegExport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	session, ok := ffmpeg.DefaultExportManager().Get(id)
	if !ok {
		response.Fail(w, http.StatusNotFound, "导出会话不存在")
		return
	}
	if err := session.Finish(r.Context()); err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _, _, size, ok := session.OutputFile()
	if !ok {
		response.Fail(w, http.StatusInternalServerError, "输出文件未生成")
		return
	}
	response.Success(w, map[string]any{"id": id, "size": size}, "")
}

func ffmpegExportOutput(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	session, ok := ffmpeg.DefaultExportManager().Get(id)
	if !ok {
		response.Fail(w, http.StatusNotFound, "导出会话不存在")
		return
	}
	path, name, mime, _, ready := session.OutputFile()
	if !ready || path == "" {
		response.Fail(w, http.StatusConflict, "导出尚未完成")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, path)
}

func deleteFFmpegExport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !ffmpeg.DefaultExportManager().Drop(id) {
		response.Fail(w, http.StatusNotFound, "导出会话不存在")
		return
	}
	response.Success(w, nil, "已删除")
}
