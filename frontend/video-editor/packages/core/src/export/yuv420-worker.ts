// @ts-nocheck
import { createI420Scratch, rgbaToI420Bt709 } from "./yuv420-sdr";

let canvas: OffscreenCanvas | null = null;
let context: OffscreenCanvasRenderingContext2D | null = null;
let scratch = null;

self.onmessage = (event: MessageEvent) => {
  const data = event.data;
  const { id, frame, width, height } = data;
  try {
    if (!canvas || canvas.width !== width || canvas.height !== height) {
      canvas = new OffscreenCanvas(width, height);
      context = canvas.getContext("2d", { willReadFrequently: true });
      scratch = null;
    }
    if (!context) throw new Error("OffscreenCanvas 2D context unavailable");
    context.clearRect(0, 0, width, height);
    context.drawImage(frame, 0, 0, width, height);
    const pixels = context.getImageData(0, 0, width, height);
    frame.close();
    let buffer: ArrayBuffer;
    if (width % 2 === 0 && height % 2 === 0) {
      if (!scratch || scratch.width !== width || scratch.height !== height) {
        scratch = createI420Scratch(width, height);
      }
      buffer = rgbaToI420Bt709(pixels.data, width, height, undefined, scratch);
    } else {
      buffer = pixels.data.buffer;
    }
    self.postMessage({ id, ok: true, buffer }, [buffer]);
  } catch (error) {
    try { frame?.close(); } catch {}
    self.postMessage({ id, ok: false, message: error instanceof Error ? error.message : String(error) });
  }
};

self.postMessage({ type: "ready" });
