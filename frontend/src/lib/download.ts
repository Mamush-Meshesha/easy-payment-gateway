import { apiFetchBlob } from './api';

/** Downloads an authenticated file (CSV export etc.) under `filename`. */
export async function downloadFile(url: string, filename: string): Promise<void> {
  const blob = await apiFetchBlob(url);
  const href = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = href;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(href);
}
