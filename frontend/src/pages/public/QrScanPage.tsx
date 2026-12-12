import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { navigate } from '@/payer/navigation';
import jsQR from 'jsqr';
import { AlertTriangle, Camera, ImageUp, RefreshCw, SwitchCamera } from 'lucide-react';
import { CheckoutShell } from '@/components/checkout/CheckoutShell';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { parseQrCheckoutTarget } from '@/lib/qrCheckout';

/** Camera frames are sampled this often; every frame would only drain the battery. */
const FRAME_SAMPLE_MS = 140;
/** Uploaded pictures are scaled down to this many pixels on the long side before decoding. */
const MAX_IMAGE_SIDE = 1600;

function cameraProblem(err: unknown): string {
  const name = err instanceof Error ? err.name : '';
  if (name === 'NotAllowedError' || name === 'PermissionDeniedError') return 'Camera access was blocked. Allow it in your browser settings, or upload a picture of the code.';
  if (name === 'NotFoundError' || name === 'DevicesNotFoundError') return 'No camera was found. Upload a picture of the code instead.';
  if (name === 'NotReadableError' || name === 'TrackStartError') return 'Another app is using the camera. Close it, or upload a picture of the code.';
  return 'The camera could not be started. Upload a picture of the code instead.';
}

function decode(source: CanvasImageSource, width: number, height: number): string | null {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  if (!ctx) return null;
  ctx.drawImage(source, 0, 0, width, height);
  const { data } = ctx.getImageData(0, 0, width, height);
  return jsQR(data, width, height, { inversionAttempts: 'attemptBoth' })?.data ?? null;
}

async function decodeFile(file: File): Promise<string | null> {
  const bitmap = await createImageBitmap(file);
  try {
    const scale = Math.min(1, MAX_IMAGE_SIDE / Math.max(bitmap.width, bitmap.height, 1));
    return decode(bitmap, Math.max(1, Math.round(bitmap.width * scale)), Math.max(1, Math.round(bitmap.height * scale)));
  } finally {
    bitmap.close();
  }
}

/** Scan an EasyPay code (camera, picture or pasted link) and open its payment page. */
export default function QrScanPage() {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const frameRef = useRef<number | null>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [cameraOn, setCameraOn] = useState(false);
  const [starting, setStarting] = useState(false);
  const [cameras, setCameras] = useState<MediaDeviceInfo[]>([]);
  const [cameraIndex, setCameraIndex] = useState(-1);
  const [problem, setProblem] = useState('');
  const [link, setLink] = useState('');

  const stopCamera = useCallback(() => {
    if (frameRef.current !== null) cancelAnimationFrame(frameRef.current);
    frameRef.current = null;
    streamRef.current?.getTracks().forEach((t) => t.stop());
    streamRef.current = null;
    if (videoRef.current) videoRef.current.srcObject = null;
    setCameraOn(false);
  }, []);

  useEffect(() => stopCamera, [stopCamera]);

  /** Opens the page an EasyPay code points to; that page checks the merchant or payment itself. */
  const open = useCallback(
    (payload: string): boolean => {
      const target = parseQrCheckoutTarget(payload, window.location.hostname);
      if (target.kind === 'merchant_pay') navigate(target.payPath);
      else if (target.kind === 'checkout') navigate(target.checkoutPath);
      else {
        setProblem(
          target.kind === 'emvco'
            ? 'This is a bank QR code, not an EasyPay code. Pay it with your banking app.'
            : target.reason,
        );
        return false;
      }
      stopCamera();
      return true;
    },
    [stopCamera],
  );

  const startCamera = async (index: number) => {
    stopCamera();
    setProblem('');
    if (!navigator.mediaDevices?.getUserMedia) {
      setProblem(window.isSecureContext ? 'This browser cannot use the camera. Upload a picture of the code instead.' : 'The camera needs a secure (https) page. Upload a picture of the code instead.');
      return;
    }
    setStarting(true);
    try {
      const device = cameras[index];
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: device ? { deviceId: { exact: device.deviceId } } : { facingMode: { ideal: 'environment' } },
      });
      streamRef.current = stream;
      if (cameras.length === 0) {
        setCameras((await navigator.mediaDevices.enumerateDevices()).filter((d) => d.kind === 'videoinput'));
      }
      setCameraIndex(index);
      const video = videoRef.current;
      if (!video) return;
      video.srcObject = stream;
      await video.play();
      setCameraOn(true);

      let last = 0;
      let lastSeen = '';
      const scan = (now: number) => {
        if (!streamRef.current) return;
        if (now - last >= FRAME_SAMPLE_MS && video.readyState === video.HAVE_ENOUGH_DATA && video.videoWidth > 0) {
          last = now;
          const found = decode(video, video.videoWidth, video.videoHeight);
          // A code that is not EasyPay's is reported once, not on every frame.
          if (found && found !== lastSeen) {
            lastSeen = found;
            if (open(found)) return;
          }
        }
        frameRef.current = requestAnimationFrame(scan);
      };
      frameRef.current = requestAnimationFrame(scan);
    } catch (err) {
      stopCamera();
      setProblem(cameraProblem(err));
    } finally {
      setStarting(false);
    }
  };

  const onFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setProblem('');
    try {
      const found = await decodeFile(file);
      if (found) open(found);
      else setProblem('No QR code was found in that picture. Try a sharper, closer photo.');
    } catch {
      setProblem('That file could not be read as a picture.');
    }
  };

  const onLink = (e: FormEvent) => {
    e.preventDefault();
    setProblem('');
    if (link.trim()) open(link);
  };

  return (
    <CheckoutShell>
      <div className="space-y-5 p-5">
        <div className="space-y-1">
          <h1 className="text-lg font-semibold">Scan to pay</h1>
          <p className="text-sm text-muted-foreground">Scan a merchant's EasyPay QR code to open its payment page.</p>
        </div>

        <div className="relative aspect-square overflow-hidden rounded-lg bg-muted">
          <video ref={videoRef} muted playsInline className={cameraOn ? 'size-full object-cover' : 'hidden'} aria-label="Camera preview" />
          {cameraOn ? (
            <div className="pointer-events-none absolute inset-[15%] rounded-xl border-2 border-white/80 shadow-[0_0_0_100vmax_rgb(0_0_0/0.35)]" aria-hidden />
          ) : (
            <div className="flex size-full flex-col items-center justify-center gap-3 p-6 text-center">
              <Camera className="size-8 text-muted-foreground" aria-hidden />
              <Button onClick={() => void startCamera(cameraIndex < 0 ? 0 : cameraIndex)} disabled={starting} className="h-11">
                {starting ? <RefreshCw className="animate-spin" aria-hidden /> : <Camera aria-hidden />}
                {starting ? 'Starting camera…' : 'Start camera'}
              </Button>
            </div>
          )}
        </div>

        {cameraOn && (
          <div className="flex justify-center gap-2">
            {cameras.length > 1 && (
              <Button variant="outline" size="sm" onClick={() => void startCamera((cameraIndex + 1) % cameras.length)}>
                <SwitchCamera aria-hidden /> Switch camera
              </Button>
            )}
            <Button variant="ghost" size="sm" onClick={stopCamera}>
              Stop camera
            </Button>
          </div>
        )}

        {problem && (
          <p role="alert" className="flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
            {problem}
          </p>
        )}

        <div className="space-y-4 border-t pt-5">
          <input ref={fileRef} type="file" accept="image/*" className="hidden" onChange={(e) => void onFile(e)} />
          <Button variant="outline" className="h-11 w-full" onClick={() => fileRef.current?.click()}>
            <ImageUp aria-hidden /> Upload a picture of the code
          </Button>
          <form onSubmit={onLink} className="space-y-2" noValidate>
            <Label htmlFor="scan-link">Or paste a payment link</Label>
            <div className="flex gap-2">
              <Input id="scan-link" value={link} onChange={(e) => setLink(e.target.value)} placeholder="https://…/checkout/…" className="h-11" />
              <Button type="submit" variant="outline" className="h-11" disabled={!link.trim()}>
                Open
              </Button>
            </div>
          </form>
        </div>
      </div>
    </CheckoutShell>
  );
}
