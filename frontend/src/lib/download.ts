import { apiFetchBlob } from './api';

/** Downloads an authenticated file (CSV export etc.) under `filename`. */
export async function downloadFile(url: string, filename: string): Promise<void> {
  saveBlob(await apiFetchBlob(url), filename);
}

/** Saves text that is already here as a file. */
export function saveText(text: string, filename: string): void {
  saveBlob(new Blob([text], { type: 'text/csv;charset=utf-8' }), filename);
}

function saveBlob(blob: Blob, filename: string): void {
  const href = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = href;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(href);
}
