// @ts-nocheck
interface PendingConversion {
  resolve(buffer: ArrayBuffer): void;
  reject(error: unknown): void;
}

export class CpuFrameConverter {
  private nextId = 1;
  private nextWorker = 0;
  private readonly pending = new Map<number, PendingConversion>();
  private disposed = false;

  private constructor(private readonly workers: Worker[]) {
    for (const worker of workers) {
      worker.onmessage = (event: MessageEvent) => this.handleMessage(event);
      worker.onerror = (event: ErrorEvent) => this.handleError(event);
    }
  }

  private handleMessage(event: MessageEvent): void {
    const data = event.data;
    if (!data || data.type === "ready") return;
    const waiter = this.pending.get(data.id);
    if (!waiter) return;
    this.pending.delete(data.id);
    if (data.ok) waiter.resolve(data.buffer);
    else waiter.reject(new Error(data.message || "Frame conversion failed"));
  }

  private handleError(event: ErrorEvent): void {
    const error = new Error(event.message || "Frame conversion worker failed");
    this.rejectAll(error);
  }

  private rejectAll(error: unknown): void {
    for (const waiter of this.pending.values()) waiter.reject(error);
    this.pending.clear();
  }

  static async create(poolSize = 1): Promise<CpuFrameConverter | null> {
    if (typeof Worker === "undefined" || typeof OffscreenCanvas === "undefined") return null;
    const count = Math.max(1, Math.floor(poolSize) || 1);
    const workers: Worker[] = [];
    try {
      const ready: Promise<Worker>[] = [];
      for (let index = 0; index < count; index++) {
        ready.push(new Promise<Worker>((resolve, reject) => {
          let worker: Worker;
          try {
            worker = new Worker(new URL("./yuv420-worker.ts", import.meta.url), {
              type: "module",
              name: `openreel-export-yuv-${index}`,
            });
            workers.push(worker);
          } catch (error) {
            reject(error);
            return;
          }
          let timer: ReturnType<typeof setTimeout> | undefined;
          const cleanup = () => {
            if (timer !== undefined) clearTimeout(timer);
            worker.removeEventListener("message", onMessage);
            worker.removeEventListener("error", onError);
          };
          const onMessage = (event: MessageEvent) => {
            if (event.data?.type !== "ready") return;
            cleanup();
            resolve(worker);
          };
          const onError = (event: ErrorEvent) => {
            cleanup();
            reject(new Error(event.message || "Frame conversion worker failed to start"));
          };
          worker.addEventListener("message", onMessage);
          worker.addEventListener("error", onError);
          timer = setTimeout(() => {
            cleanup();
            reject(new Error("Frame conversion worker timed out"));
          }, 4000);
        }));
      }
      const readyWorkers = await Promise.all(ready);
      return new CpuFrameConverter(readyWorkers);
    } catch (error) {
      for (const worker of workers) {
        try { worker.terminate(); } catch {}
      }
      console.warn("[export] worker frame conversion unavailable, using main-thread conversion", error);
      return null;
    }
  }

  convert(frame: ImageBitmap, width: number, height: number): Promise<ArrayBuffer> {
    if (this.disposed || this.workers.length === 0) return Promise.reject(new Error("Frame converter disposed"));
    const id = this.nextId++;
    const worker = this.workers[this.nextWorker++ % this.workers.length];
    return new Promise<ArrayBuffer>((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      try {
        worker.postMessage({ id, frame, width, height }, [frame]);
      } catch (error) {
        this.pending.delete(id);
        reject(error);
      }
    });
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    for (const worker of this.workers) {
      try { worker.terminate(); } catch {}
    }
    this.rejectAll(new Error("Frame converter disposed"));
  }
}
