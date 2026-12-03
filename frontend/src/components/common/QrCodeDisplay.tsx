import React, { useEffect, useState } from 'react';
import QRCode from 'qrcode';
import { Download, AlertCircle, QrCode } from 'lucide-react';

interface QrCodeDisplayProps {
  value: string;
  size?: number;
  title?: string;
  subtitle?: string;
  downloadFileName?: string;
  showDownload?: boolean;
  compact?: boolean;
}

/**
 * Generates and renders a crisp, downloadable PNG/DataURL QR code for checkout links.
 */
export const QrCodeDisplay: React.FC<QrCodeDisplayProps> = ({
  value,
  size = 220,
  title,
  subtitle,
  downloadFileName = 'easypay-checkout-qr.png',
  showDownload = true,
  compact = false,
}) => {
  const [qrState, setQrState] = useState<{
    forValue: string;
    dataUrl: string;
    error: string;
  }>({ forValue: '', dataUrl: '', error: '' });

  useEffect(() => {
    if (!value) return;

    let active = true;
    QRCode.toDataURL(value, {
      width: size * 2,
      margin: 2,
      errorCorrectionLevel: 'M',
      color: {
        dark: '#0f172a',
        light: '#ffffff',
      },
    })
      .then((url) => {
        if (active) {
          setQrState({ forValue: value, dataUrl: url, error: '' });
        }
      })
      .catch((err: unknown) => {
        if (active) {
          const message = err instanceof Error ? err.message : 'Failed to generate QR code.';
          setQrState({ forValue: value, dataUrl: '', error: message });
        }
      });

    return () => {
      active = false;
    };
  }, [value, size]);

  if (!value) {
    return (
      <div className="flex items-center gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
        <AlertCircle size={16} className="shrink-0" />
        <span>No checkout link provided for QR generation.</span>
      </div>
    );
  }

  const dataUrl = qrState.forValue === value ? qrState.dataUrl : '';
  const error = qrState.forValue === value ? qrState.error : '';

  if (error) {
    return (
      <div className="flex items-center gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
        <AlertCircle size={16} className="shrink-0" />
        <span>{error}</span>
      </div>
    );
  }

  return (
    <div
      className={`flex flex-col items-center rounded-2xl border border-slate-200 bg-white shadow-sm ${
        compact ? 'gap-2 p-2.5' : 'gap-3 p-5'
      }`}
    >
      {title && (
        <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
          <QrCode size={14} className="text-emerald-600" />
          <span>{title}</span>
        </div>
      )}

      {dataUrl ? (
        <img
          src={dataUrl}
          alt={title || 'Checkout QR Code'}
          width={size}
          height={size}
          className={`rounded-xl border border-slate-100 bg-white ${compact ? 'p-1' : 'p-2'}`}
        />
      ) : (
        <div
          style={{ width: size, height: size }}
          className="animate-pulse rounded-xl bg-slate-100"
        />
      )}

      {subtitle && (
        <p className="text-center text-xs text-slate-500 max-w-xs break-words">{subtitle}</p>
      )}

      {showDownload && dataUrl && (
        <a
          href={dataUrl}
          download={downloadFileName}
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100 transition-colors"
        >
          <Download size={14} />
          Download QR PNG
        </a>
      )}
    </div>
  );
};
