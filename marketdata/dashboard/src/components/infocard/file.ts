import { ApiError } from '../../api';

export function errLabel(e: unknown): string {
  if (e instanceof ApiError) return `${e.code}: ${e.message}`;
  return e instanceof Error ? e.message : String(e);
}

export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return '—';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

// base64ToBytes decodes artifact_download contentBase64 (plan §5) without
// silent truncation: atob throws on invalid input and every byte is kept
// so sha256Hex verifies the complete file before saving.
export function base64ToBytes(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export async function sha256Hex(bytes: Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', bytes as unknown as BufferSource);
  return Array.from(new Uint8Array(digest)).map((b) => b.toString(16).padStart(2, '0')).join('');
}

// saveBlob triggers the browser download via <a download> (plan §5: the
// CSRF header requires fetch, so bytes are already in memory).
export function saveBlob(bytes: Uint8Array, fileName: string, profile: string): void {
  const type = profile === 'new-csv' ? 'text/csv;charset=utf-8' : 'application/octet-stream';
  const blob = new Blob([bytes as unknown as BlobPart], { type });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  // WHY delayed revoke: revoking in the same tick can cancel the download
  // before the browser has read the blob URL.
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
