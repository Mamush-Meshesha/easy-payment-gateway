import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate, Link } from 'react-router-dom';
import toast from 'react-hot-toast';
import jsQR from 'jsqr';
import {
  Camera,
  CameraOff,
  Upload,
  Link2,
  QrCode,
  ShieldCheck,
  AlertTriangle,
  ArrowRight,
  RefreshCw,
  CheckCircle2,
  Loader2,
  Lock,
} from 'lucide-react';
import { apiFetch } from '@/lib/api';
import { parseQrCheckoutTarget, type ParsedQrTarget } from '@/lib/qrCheckout';

type ScanTab = 'camera' | 'upload' | 'manual';

interface CheckoutPreview {
  id: string;
  merchantName: string;
  amount: number;
  currency: string;
  status: string;
  allowedPaymentMethods: string[];
}

interface MerchantQrPreview {
  merchantId: string;
  merchantName: string;
  allowedPaymentMethods: string[];
}

interface BarcodeDetectorResult {
  rawValue?: string;
}

interface BarcodeDetectorInstance {
  detect: (source: ImageBitmapSource) => Promise<BarcodeDetectorResult[]>;
}

declare global {
  interface Window {
    BarcodeDetector?: new (options?: { formats?: string[] }) => BarcodeDetectorInstance;
  }
}

const FRAME_SAMPLE_INTERVAL_MS = 140;
const MAX_UPLOAD_DIMENSION = 1600;

function formatMinorUnits(amountMinor: number, currency: string): string {
  return `${(amountMinor / 100).toFixed(2)} ${currency || 'ETB'}`;
}

function getCameraErrorMessage(err: unknown): string {
  if (!(err instanceof Error)) {
    return 'Unable to access device camera. Use Upload QR Image or Paste Link below.';
  }
  switch (err.name) {
    case 'NotAllowedError':
    case 'PermissionDeniedError':
      return 'Camera permission was denied. Allow camera access in browser settings or upload a QR image below.';
    case 'NotFoundError':
    case 'DevicesNotFoundError':
      return 'No camera detected on this device. Upload a QR screenshot or paste a checkout link instead.';
    case 'NotReadableError':
    case 'TrackStartError':
      return 'Camera is currently in use by another application. Close the other app or upload a QR image.';
    default:
      return `Camera error: ${err.message}. You can still upload a QR image or paste a checkout link.`;
  }
}

async function decodeImageFileWithJsQr(file: File): Promise<string | null> {
  const objectUrl = URL.createObjectURL(file);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const element = new Image();
      element.onload = () => resolve(element);
      element.onerror = () => reject(new Error('Selected file could not be loaded as an image.'));
      element.src = objectUrl;
    });

    const scale = Math.min(1, MAX_UPLOAD_DIMENSION / Math.max(img.width, img.height, 1));
    const width = Math.max(1, Math.round(img.width * scale));
    const height = Math.max(1, Math.round(img.height * scale));

    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    if (!ctx) {
      throw new Error('Browser 2D canvas context is unavailable.');
    }

    ctx.drawImage(img, 0, 0, width, height);
    const imageData = ctx.getImageData(0, 0, width, height);
    const decoded = jsQR(imageData.data, imageData.width, imageData.height, {
      inversionAttempts: 'attemptBoth',
    });

    return decoded?.data ?? null;
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}

const QrScanPage: React.FC = () => {
  const navigate = useNavigate();

  const [activeTab, setActiveTab] = useState<ScanTab>('camera');
  const [autoRedirect, setAutoRedirect] = useState<boolean>(true);
  const [manualInput, setManualInput] = useState<string>('');

  // Camera state
  const [isCameraActive, setIsCameraActive] = useState<boolean>(false);
  const [isStartingCamera, setIsStartingCamera] = useState<boolean>(false);
  const [cameraError, setCameraError] = useState<string>('');
  const [videoDevices, setVideoDevices] = useState<MediaDeviceInfo[]>([]);
  const [selectedDeviceIndex, setSelectedDeviceIndex] = useState<number>(0);

  // Verification / preview state
  const [isValidatingSession, setIsValidatingSession] = useState<boolean>(false);
  const [scanError, setScanError] = useState<string>('');
  const [emvcoResult, setEmvcoResult] = useState<Extract<ParsedQrTarget, { kind: 'emvco' }> | null>(null);
  const [checkoutPreview, setCheckoutPreview] = useState<CheckoutPreview | null>(null);
  const [merchantPreview, setMerchantPreview] = useState<MerchantQrPreview | null>(null);
  const [lastScannedText, setLastScannedText] = useState<string>('');

  const videoRef = useRef<HTMLVideoElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const rafIdRef = useRef<number | null>(null);
  const lastFrameTimeRef = useRef<number>(0);
  const isProcessingScanRef = useRef<boolean>(false);
  const lastScannedTextRef = useRef<string>('');
  const handleDecodedPayloadRef = useRef<(rawPayload: string) => Promise<void>>(async () => {});

  const stopCamera = useCallback(() => {
    if (rafIdRef.current !== null) {
      cancelAnimationFrame(rafIdRef.current);
      rafIdRef.current = null;
    }
    if (streamRef.current) {
      streamRef.current.getTracks().forEach((track) => track.stop());
      streamRef.current = null;
    }
    if (videoRef.current) {
      videoRef.current.srcObject = null;
    }
    setIsCameraActive(false);
    setIsStartingCamera(false);
  }, []);

  useEffect(() => {
    return () => {
      stopCamera();
    };
  }, [stopCamera]);

  const handleDecodedPayload = useCallback(
    async (rawPayload: string) => {
      if (isProcessingScanRef.current) return;
      isProcessingScanRef.current = true;

      setScanError('');
      setEmvcoResult(null);
      setCheckoutPreview(null);
      setMerchantPreview(null);
      const trimmedPayload = rawPayload.trim();
      lastScannedTextRef.current = trimmedPayload;
      setLastScannedText(trimmedPayload);

      const parsed = parseQrCheckoutTarget(rawPayload, window.location.hostname);

      if (parsed.kind === 'invalid') {
        setScanError(parsed.reason);
        toast.error('Invalid or untrusted QR payload');
        isProcessingScanRef.current = false;
        return;
      }

      if (parsed.kind === 'emvco') {
        stopCamera();
        setEmvcoResult(parsed);
        toast.success('Decoded EMVCo Merchant QR payload');
        isProcessingScanRef.current = false;
        return;
      }

      if (parsed.kind === 'merchant_pay') {
        setIsValidatingSession(true);
        try {
          const data = await apiFetch(`/api/v1/checkout/merchants/${parsed.merchantId}`, {
            requireAuth: false,
          });
          const preview: MerchantQrPreview = {
            merchantId: data.merchantId || parsed.merchantId,
            merchantName: data.merchantName || 'Merchant',
            allowedPaymentMethods: Array.isArray(data.allowedPaymentMethods)
              ? data.allowedPaymentMethods
              : ['TELEBIRR', 'CARD'],
          };
          stopCamera();
          setMerchantPreview(preview);
          if (autoRedirect) {
            toast.success(`Verified ${preview.merchantName} — opening payment page...`);
            navigate(parsed.payPath);
            return;
          }
        } catch (err: unknown) {
          const message =
            err instanceof Error ? err.message : 'Merchant QR could not be verified.';
          setScanError(`Merchant verification failed: ${message}`);
          toast.error('Merchant QR unavailable');
        } finally {
          setIsValidatingSession(false);
          isProcessingScanRef.current = false;
        }
        return;
      }

      // Verify the live payment session with payment-service before redirecting
      setIsValidatingSession(true);
      try {
        const data = await apiFetch(`/api/v1/checkout/payments/${parsed.paymentId}`, {
          requireAuth: false,
        });

        const preview: CheckoutPreview = {
          id: data.id || parsed.paymentId,
          merchantName: data.merchantName || 'Merchant',
          amount: Number(data.amount ?? 0),
          currency: data.currency || 'ETB',
          status: data.status || 'UNKNOWN',
          allowedPaymentMethods: Array.isArray(data.allowedPaymentMethods)
            ? data.allowedPaymentMethods
            : ['CARD'],
        };

        stopCamera();
        setCheckoutPreview(preview);

        if (autoRedirect) {
          toast.success(`Checkout session verified — redirecting to ${preview.merchantName}...`);
          navigate(parsed.checkoutPath);
          return;
        }
      } catch (err: unknown) {
        const message =
          err instanceof Error
            ? err.message
            : 'Unable to load payment session. The checkout link may have expired.';
        setScanError(`Payment lookup failed (${parsed.paymentId}): ${message}`);
        toast.error('Payment session not found or unavailable');
      } finally {
        setIsValidatingSession(false);
        isProcessingScanRef.current = false;
      }
    },
    [autoRedirect, navigate, stopCamera]
  );

  useEffect(() => {
    handleDecodedPayloadRef.current = handleDecodedPayload;
  }, [handleDecodedPayload]);

  const startCamera = useCallback(
    async (deviceIndexOverride?: number) => {
      stopCamera();
      setCameraError('');
      setScanError('');

      if (!window.isSecureContext && window.location.hostname !== 'localhost' && window.location.hostname !== '127.0.0.1') {
        setCameraError('Live camera access requires HTTPS. Please open this page over HTTPS or upload a QR image below.');
        return;
      }

      if (!navigator.mediaDevices?.getUserMedia) {
        setCameraError('This browser does not support camera capture. Use Upload QR Image or Paste Link instead.');
        return;
      }

      setIsStartingCamera(true);
      try {
        let devices = videoDevices;
        if (navigator.mediaDevices.enumerateDevices && devices.length === 0) {
          const allDevices = await navigator.mediaDevices.enumerateDevices();
          devices = allDevices.filter((d) => d.kind === 'videoinput');
          setVideoDevices(devices);
        }

        const idx = deviceIndexOverride ?? selectedDeviceIndex;
        const chosenDevice = devices[idx];

        const videoConstraint: MediaTrackConstraints = chosenDevice?.deviceId
          ? { deviceId: { exact: chosenDevice.deviceId } }
          : { facingMode: { ideal: 'environment' } };

        const stream = await navigator.mediaDevices.getUserMedia({
          video: videoConstraint,
          audio: false,
        });

        streamRef.current = stream;
        if (videoRef.current) {
          videoRef.current.srcObject = stream;
          await videoRef.current.play();
        }

        setIsCameraActive(true);
        setIsStartingCamera(false);

        const tick = (timestamp: number) => {
          if (!videoRef.current || !canvasRef.current || !streamRef.current) {
            return;
          }

          if (timestamp - lastFrameTimeRef.current >= FRAME_SAMPLE_INTERVAL_MS) {
            lastFrameTimeRef.current = timestamp;
            const video = videoRef.current;

            if (video.readyState === video.HAVE_ENOUGH_DATA && video.videoWidth > 0) {
              const canvas = canvasRef.current;
              canvas.width = video.videoWidth;
              canvas.height = video.videoHeight;
              const ctx = canvas.getContext('2d', { willReadFrequently: true });

              if (ctx) {
                ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
                const imageData = ctx.getImageData(0, 0, canvas.width, canvas.height);
                const decoded = jsQR(imageData.data, imageData.width, imageData.height, {
                  inversionAttempts: 'dontInvert',
                });

                if (decoded?.data && decoded.data !== lastScannedTextRef.current) {
                  void handleDecodedPayloadRef.current(decoded.data);
                  return;
                }
              }
            }
          }

          rafIdRef.current = requestAnimationFrame(tick);
        };

        rafIdRef.current = requestAnimationFrame(tick);
      } catch (err: unknown) {
        stopCamera();
        setCameraError(getCameraErrorMessage(err));
      }
    },
    [selectedDeviceIndex, stopCamera, videoDevices]
  );

  const handleSwitchCamera = () => {
    if (videoDevices.length <= 1) return;
    const nextIdx = (selectedDeviceIndex + 1) % videoDevices.length;
    setSelectedDeviceIndex(nextIdx);
    void startCamera(nextIdx);
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    setScanError('');
    setEmvcoResult(null);
    setCheckoutPreview(null);

    try {
      // Fast path using native BarcodeDetector if available, falling back to jsQR
      let decodedText: string | null = null;
      if (window.BarcodeDetector) {
        try {
          const detector = new window.BarcodeDetector({ formats: ['qr_code'] });
          const bitmap = await createImageBitmap(file);
          const barcodes = await detector.detect(bitmap);
          bitmap.close();
          if (barcodes[0]?.rawValue) {
            decodedText = barcodes[0].rawValue;
          }
        } catch {
          // Fall through cleanly to jsQR canvas decoder below
        }
      }

      if (!decodedText) {
        decodedText = await decodeImageFileWithJsQr(file);
      }

      if (!decodedText) {
        setScanError('No readable QR code found in that image. Ensure the QR code is sharp and unobstructed.');
        return;
      }

      await handleDecodedPayload(decodedText);
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to decode uploaded image.';
      setScanError(message);
    } finally {
      e.target.value = '';
    }
  };

  const handleManualSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!manualInput.trim()) {
      setScanError('Paste an EasyPay checkout URL or payment UUID.');
      return;
    }
    await handleDecodedPayload(manualInput);
  };

  const handleReset = () => {
    setScanError('');
    setEmvcoResult(null);
    setCheckoutPreview(null);
    setMerchantPreview(null);
    setLastScannedText('');
    if (activeTab === 'camera') {
      void startCamera();
    }
  };

  const switchTab = (tab: ScanTab) => {
    if (tab !== 'camera') {
      stopCamera();
    }
    setActiveTab(tab);
    setScanError('');
  };

  return (
    <div className="min-h-[100dvh] bg-slate-950 py-6 sm:py-10 px-4 font-sans flex flex-col items-center justify-center">
      <div className="w-full max-w-lg">
        {/* Clean Minimal Top Header (No website navbar) */}
        <div className="text-center mb-5">
          <div className="inline-flex items-center gap-2 rounded-full bg-emerald-500/15 border border-emerald-500/30 px-3.5 py-1 text-xs font-bold uppercase tracking-wider text-emerald-400 mb-3">
            <QrCode size={14} />
            EasyPay Scanner
          </div>
          <h1 className="text-2xl sm:text-3xl font-extrabold tracking-tight text-white mb-1.5">
            Scan to Pay
          </h1>
          <p className="text-slate-400 text-xs sm:text-sm max-w-sm mx-auto">
            Scan a merchant&apos;s QR code or upload a QR image to pay instantly.
          </p>
          <div className="mt-3 flex justify-center">
            <Link
              to="/qr"
              className="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-900 px-3.5 py-1.5 text-xs font-semibold text-slate-200 hover:bg-slate-800 transition-colors"
            >
              <QrCode size={14} className="text-emerald-400" />
              Show My Merchant QR →
            </Link>
          </div>
        </div>

        {/* Main Card */}
        <div className="rounded-3xl border border-slate-200 bg-white shadow-xl shadow-slate-200/50 overflow-hidden">
          {/* Method Switcher Tabs */}
          <div className="grid grid-cols-3 border-b border-slate-100 bg-slate-50/70 p-2 gap-1.5">
            <button
              type="button"
              onClick={() => switchTab('camera')}
              className={`flex items-center justify-center gap-2 rounded-2xl py-2.5 px-3 text-sm font-semibold transition-all ${
                activeTab === 'camera'
                  ? 'bg-white text-slate-900 shadow-sm border border-slate-200/70'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              <Camera size={16} />
              <span>Camera</span>
            </button>
            <button
              type="button"
              onClick={() => switchTab('upload')}
              className={`flex items-center justify-center gap-2 rounded-2xl py-2.5 px-3 text-sm font-semibold transition-all ${
                activeTab === 'upload'
                  ? 'bg-white text-slate-900 shadow-sm border border-slate-200/70'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              <Upload size={16} />
              <span>Upload Image</span>
            </button>
            <button
              type="button"
              onClick={() => switchTab('manual')}
              className={`flex items-center justify-center gap-2 rounded-2xl py-2.5 px-3 text-sm font-semibold transition-all ${
                activeTab === 'manual'
                  ? 'bg-white text-slate-900 shadow-sm border border-slate-200/70'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              <Link2 size={16} />
              <span>Paste Link / ID</span>
            </button>
          </div>

          <div className="p-6 sm:p-8 space-y-6">
            {/* Auto-Redirect Control */}
            <div className="flex items-center justify-between rounded-xl border border-slate-100 bg-slate-50 px-4 py-3">
              <div>
                <div className="text-sm font-semibold text-slate-800">Auto-open checkout on scan</div>
                <div className="text-xs text-slate-500">
                  Redirects immediately after verifying the payment session with EasyPay.
                </div>
              </div>
              <label className="relative inline-flex cursor-pointer items-center">
                <input
                  type="checkbox"
                  checked={autoRedirect}
                  onChange={(e) => setAutoRedirect(e.target.checked)}
                  className="sr-only peer"
                />
                <div className="h-6 w-11 rounded-full bg-slate-300 peer-checked:bg-emerald-500 transition-colors after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:h-5 after:w-5 after:rounded-full after:bg-white after:transition-transform peer-checked:after:translate-x-5" />
              </label>
            </div>

            {/* Tab 1: Live Camera */}
            {activeTab === 'camera' && (
              <div className="space-y-4">
                <div className="relative aspect-[4/3] w-full overflow-hidden rounded-2xl bg-slate-950 border border-slate-200 flex items-center justify-center">
                  <video
                    ref={videoRef}
                    playsInline
                    muted
                    className={`h-full w-full object-cover ${isCameraActive ? 'block' : 'hidden'}`}
                  />
                  <canvas ref={canvasRef} className="hidden" />

                  {/* Scan Frame Overlay */}
                  {isCameraActive && (
                    <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
                      <div className="h-52 w-52 rounded-2xl border-2 border-emerald-400 shadow-[0_0_0_9999px_rgba(2,6,23,0.45)]" />
                    </div>
                  )}

                  {!isCameraActive && (
                    <div className="flex flex-col items-center justify-center px-6 text-center text-slate-300">
                      <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-slate-800 text-emerald-400">
                        {isStartingCamera ? <Loader2 size={28} className="animate-spin" /> : <Camera size={28} />}
                      </div>
                      <p className="text-sm font-semibold text-white mb-1">
                        {isStartingCamera ? 'Starting camera...' : 'Camera scanner ready'}
                      </p>
                      <p className="text-xs text-slate-400 max-w-xs mb-5">
                        Camera frames are processed locally inside your browser and are never uploaded.
                      </p>
                      {!isStartingCamera && (
                        <button
                          type="button"
                          onClick={() => void startCamera()}
                          className="inline-flex items-center gap-2 rounded-xl bg-emerald-500 px-5 py-2.5 text-sm font-bold text-white shadow-md hover:bg-emerald-600 transition-colors"
                        >
                          <Camera size={16} />
                          Start Camera Scanner
                        </button>
                      )}
                    </div>
                  )}
                </div>

                {isCameraActive && (
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <button
                      type="button"
                      onClick={stopCamera}
                      className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-4 py-2 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <CameraOff size={16} />
                      Stop Camera
                    </button>

                    {videoDevices.length > 1 && (
                      <button
                        type="button"
                        onClick={handleSwitchCamera}
                        className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-4 py-2 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                      >
                        <RefreshCw size={16} />
                        Switch Camera
                      </button>
                    )}
                  </div>
                )}

                {cameraError && (
                  <div className="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
                    <AlertTriangle size={18} className="shrink-0 text-amber-600 mt-0.5" />
                    <div>
                      <p className="font-semibold">Camera unavailable</p>
                      <p className="text-amber-800 mt-0.5">{cameraError}</p>
                    </div>
                  </div>
                )}
              </div>
            )}

            {/* Tab 2: Upload QR Image */}
            {activeTab === 'upload' && (
              <label className="flex flex-col items-center justify-center rounded-2xl border-2 border-dashed border-slate-300 bg-slate-50/70 px-6 py-12 text-center cursor-pointer hover:border-emerald-400 hover:bg-emerald-50/30 transition-colors">
                <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-xl bg-emerald-100 text-emerald-600">
                  <Upload size={22} />
                </div>
                <p className="text-sm font-bold text-slate-800">Click to select a QR code image</p>
                <p className="text-xs text-slate-500 mt-1">Supports PNG, JPG, WebP, or SVG screenshots</p>
                <input
                  type="file"
                  accept="image/*"
                  onChange={handleFileChange}
                  className="hidden"
                />
              </label>
            )}

            {/* Tab 3: Manual Paste */}
            {activeTab === 'manual' && (
              <form onSubmit={handleManualSubmit} className="space-y-4">
                <div>
                  <label htmlFor="manual-qr-input" className="block text-sm font-semibold text-slate-700 mb-2">
                    Checkout URL or Payment UUID
                  </label>
                  <input
                    id="manual-qr-input"
                    type="text"
                    value={manualInput}
                    onChange={(e) => setManualInput(e.target.value)}
                    placeholder="https://easy-payment-gateway.vercel.app/checkout/01a236df-..."
                    className="w-full rounded-xl border border-slate-300 px-4 py-3 text-sm font-mono text-slate-900 focus:border-emerald-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/20"
                  />
                </div>
                <button
                  type="submit"
                  disabled={isValidatingSession}
                  className="w-full inline-flex items-center justify-center gap-2 rounded-xl bg-slate-900 px-5 py-3 text-sm font-bold text-white hover:bg-slate-800 disabled:opacity-60 transition-colors"
                >
                  {isValidatingSession ? (
                    <>
                      <Loader2 size={16} className="animate-spin" />
                      Verifying Payment Session...
                    </>
                  ) : (
                    <>
                      Verify &amp; Open Checkout
                      <ArrowRight size={16} />
                    </>
                  )}
                </button>
              </form>
            )}

            {/* Loading Indicator */}
            {isValidatingSession && activeTab !== 'manual' && (
              <div className="flex items-center justify-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm font-semibold text-emerald-800">
                <Loader2 size={16} className="animate-spin" />
                <span>Verifying payment session...</span>
              </div>
            )}

            {/* Validation / Lookup Error */}
            {scanError && (
              <div className="flex items-start gap-3 rounded-2xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-900">
                <AlertTriangle size={18} className="shrink-0 text-rose-600 mt-0.5" />
                <div className="flex-1">
                  <p className="font-bold">Could not open checkout</p>
                  <p className="mt-1 text-rose-800">{scanError}</p>
                  {lastScannedText && (
                    <p className="mt-2 rounded-lg bg-white/80 px-2.5 py-1.5 font-mono text-xs text-slate-600 break-all border border-rose-100">
                      Payload: {lastScannedText}
                    </p>
                  )}
                </div>
              </div>
            )}

            {/* EMVCo Decoded Payload Notice */}
            {emvcoResult && (
              <div className="rounded-2xl border border-blue-200 bg-blue-50/70 p-5 space-y-3">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2 font-bold text-slate-900">
                    <QrCode size={18} className="text-blue-600" />
                    <span>EMVCo QR Detected</span>
                  </div>
                  <span
                    className={`rounded-full px-2.5 py-0.5 text-xs font-bold ${
                      emvcoResult.crcValid
                        ? 'bg-emerald-100 text-emerald-700'
                        : 'bg-amber-100 text-amber-800'
                    }`}
                  >
                    {emvcoResult.crcValid ? 'CRC-16 Valid' : 'CRC Unverified'}
                  </span>
                </div>
                <div className="grid grid-cols-2 gap-3 text-sm">
                  <div>
                    <div className="text-xs text-slate-500">Merchant</div>
                    <div className="font-semibold text-slate-900">{emvcoResult.merchantName || 'Unknown'}</div>
                  </div>
                  <div>
                    <div className="text-xs text-slate-500">Amount</div>
                    <div className="font-semibold text-slate-900">
                      {emvcoResult.amount ? `${emvcoResult.amount} ${emvcoResult.currency || ''}` : 'Dynamic / Open'}
                    </div>
                  </div>
                </div>
                <p className="text-xs text-slate-600">
                  This is a raw EMVCo bank/telecom QR string rather than an EasyPay hosted checkout URL. Scan it directly with your mobile money app (Telebirr/CBE Birr), or scan an EasyPay Checkout QR (`/checkout/&lt;paymentId&gt;`) to pay in-browser.
                </p>
              </div>
            )}

            {/* Verified Static Merchant QR Preview */}
            {merchantPreview && (
              <div className="rounded-2xl border border-emerald-200 bg-emerald-50/60 p-5 space-y-4">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2 text-emerald-800 font-bold">
                    <CheckCircle2 size={18} className="text-emerald-600" />
                    <span>Verified EasyPay Merchant</span>
                  </div>
                  <span className="rounded-full bg-white px-2.5 py-0.5 text-xs font-bold text-emerald-700 border border-emerald-200">
                    STATIC QR
                  </span>
                </div>

                <div className="rounded-xl bg-white p-4 border border-emerald-100">
                  <div className="text-xs text-slate-500">Merchant</div>
                  <div className="font-extrabold text-lg text-slate-900">
                    {merchantPreview.merchantName}
                  </div>
                </div>

                <div className="flex flex-wrap gap-2.5">
                  <button
                    type="button"
                    onClick={() => navigate(`/pay/${merchantPreview.merchantId}`)}
                    className="flex-1 min-h-[46px] inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-5 py-3 text-sm font-bold text-white shadow-sm hover:bg-emerald-700 transition-colors"
                  >
                    Enter Amount &amp; Pay
                    <ArrowRight size={16} />
                  </button>
                  <button
                    type="button"
                    onClick={handleReset}
                    className="min-h-[46px] inline-flex items-center justify-center rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    Scan Another
                  </button>
                </div>
              </div>
            )}

            {/* Verified Checkout Preview (shown when Auto-redirect is OFF or payment already complete) */}
            {checkoutPreview && (
              <div className="rounded-2xl border border-emerald-200 bg-emerald-50/60 p-5 space-y-4">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2 text-emerald-800 font-bold">
                    <CheckCircle2 size={18} className="text-emerald-600" />
                    <span>Verified EasyPay Checkout</span>
                  </div>
                  <span className="rounded-full bg-white px-2.5 py-0.5 text-xs font-bold text-slate-700 border border-emerald-200">
                    {checkoutPreview.status}
                  </span>
                </div>

                <div className="grid grid-cols-2 gap-4 rounded-xl bg-white p-4 border border-emerald-100">
                  <div>
                    <div className="text-xs text-slate-500">Merchant</div>
                    <div className="font-bold text-slate-900">{checkoutPreview.merchantName}</div>
                  </div>
                  <div>
                    <div className="text-xs text-slate-500">Amount Due</div>
                    <div className="font-extrabold text-slate-900">
                      {formatMinorUnits(checkoutPreview.amount, checkoutPreview.currency)}
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap gap-3">
                  <button
                    type="button"
                    onClick={() => navigate(`/checkout/${checkoutPreview.id}`)}
                    className="flex-1 inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-5 py-3 text-sm font-bold text-white shadow-sm hover:bg-emerald-700 transition-colors"
                  >
                    Proceed to Checkout
                    <ArrowRight size={16} />
                  </button>
                  <button
                    type="button"
                    onClick={handleReset}
                    className="inline-flex items-center justify-center rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    Scan Another
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* Security Footer */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 bg-slate-50 px-6 py-3.5 text-xs text-slate-500">
            <span className="inline-flex items-center gap-1.5">
              <ShieldCheck size={14} className="text-emerald-600" />
              Open-redirect protection enabled
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Lock size={13} />
              <Link to="/products/qr-payments" className="hover:text-slate-800 underline">
                About EasyPay QR Payments
              </Link>
            </span>
          </div>
        </div>
      </div>
    </div>
  );
};

export default QrScanPage;

