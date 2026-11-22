"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { Camera, CameraOff, ScanLine } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils/cn";

interface BarcodeScannerProps {
  onScan: (code: string) => void;
  label?: string;
  className?: string;
}

/**
 * BarcodeDetector API (Chrome/Android). Fallback — ручной ввод
 * (сканеры-пистолеты работают как HID-клавиатура: ввод + Enter).
 */
export function BarcodeScanner({ onScan, label, className }: BarcodeScannerProps) {
  const t = useTranslations("mobile.scanner");
  const videoRef = React.useRef<HTMLVideoElement>(null);
  const streamRef = React.useRef<MediaStream | null>(null);
  const detectorRef = React.useRef<any>(null);
  const rafRef = React.useRef<number>(0);

  const [active, setActive] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [manualCode, setManualCode] = React.useState("");

  const stop = React.useCallback(() => {
    cancelAnimationFrame(rafRef.current);
    streamRef.current?.getTracks().forEach((tr) => tr.stop());
    streamRef.current = null;
    setActive(false);
  }, []);

  // Очистка при unmount
  React.useEffect(() => stop, [stop]);

  const start = React.useCallback(async () => {
    setError(null);
    try {
      // BarcodeDetector доступен?
      if (!("BarcodeDetector" in window)) {
        throw new Error(t("unsupported"));
      }

      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "environment" },
        audio: false,
      });
      streamRef.current = stream;

      if (videoRef.current) {
        videoRef.current.srcObject = stream;
        await videoRef.current.play();
      }

      const detector = new (window as any).BarcodeDetector({
        formats: ["ean_13", "ean_8", "code_128", "code_39", "qr_code"],
      });
      detectorRef.current = detector;
      setActive(true);

      // Цикл детекции
      const detectLoop = async () => {
        if (!videoRef.current || !detectorRef.current) return;
        try {
          const codes = await detectorRef.current.detect(videoRef.current);
          if (codes?.length > 0 && codes[0].rawValue) {
            onScan(codes[0].rawValue);
            stop();
            return;
          }
        } catch {
          // transient (blur/frame) — продолжаем
        }
        rafRef.current = requestAnimationFrame(detectLoop);
      };
      rafRef.current = requestAnimationFrame(detectLoop);
    } catch (err: any) {
      setError(err?.message ?? t("cameraError"));
      setActive(false);
    }
  }, [onScan, stop, t]);

  return (
    <div className={cn("space-y-3", className)}>
      <div className="relative overflow-hidden rounded-lg border bg-black">
        <video
          ref={videoRef}
          className={cn("aspect-[4/3] w-full object-cover", !active && "opacity-30")}
          playsInline
          muted
        />
        {/* Рамка-прицел */}
        {active && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
            <div className="h-1/3 w-2/3 rounded-lg border-2 border-white/70">
              <ScanLine className="m-auto h-full w-full animate-pulse text-white/50" />
            </div>
          </div>
        )}
        {!active && (
          <div className="absolute inset-0 flex items-center justify-center">
            <CameraOff className="h-10 w-10 text-white/50" />
          </div>
        )}
      </div>

      {error && (
        <p className="text-sm text-destructive" role="alert">{error}</p>
      )}

      <div className="grid grid-cols-2 gap-2">
        <Button variant={active ? "secondary" : "default"} onClick={active ? stop : start}>
          <Camera className="h-4 w-4" />
          {active ? t("stop") : (label ?? t("start"))}
        </Button>

        {/* Fallback: ручной ввод (HID-сканер = клавиатура) */}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (manualCode.trim()) {
              onScan(manualCode.trim());
              setManualCode("");
            }
          }}
          className="flex gap-1"
        >
          <input
            className="h-10 w-full rounded-md border bg-background px-3 text-sm"
            placeholder={t("manual")}
            value={manualCode}
            onChange={(e) => setManualCode(e.target.value)}
          />
          <Button type="submit" size="icon" aria-label={t("submit")}>
            <ScanLine className="h-4 w-4" />
          </Button>
        </form>
      </div>
    </div>
  );
}