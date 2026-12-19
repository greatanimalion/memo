import { FfmpegExportBackend, setEncoderBackendFactory } from "@openreel/core";

let installed = false;

export function installFFmpegExportBackend(): void {
  if (installed) return;
  installed = true;
  setEncoderBackendFactory(async (_mediabunny, context) => {
    try {
      return await FfmpegExportBackend.create(context);
    } catch (error) {
      console.warn("[export-ffmpeg] native backend unavailable, falling back to WebCodecs:", error);
      return null;
    }
  });
}
