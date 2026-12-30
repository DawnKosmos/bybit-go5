// Pure read model for the stock view (Bestand und Qualität).
// WHY separate module: Node's test loader strips .ts but not .tsx, so
// the B2 regression (storage_get has no `items`) is pinned here
// deterministically instead of relying on a browser crash report.
import type { CatalogRow } from './types';

// Backend contract (app.StorageResult): {logicalBytes, objects,
// reserveBytes} — deliberately no items/rawBytes/derivedBytes.
export interface StorageData {
  logicalBytes?: number;
  objects?: number;
  reserveBytes?: number;
}

export interface CatalogData {
  items?: CatalogRow[];
}

export function storageTotals(d: StorageData | undefined | null) {
  return {
    logicalBytes: d?.logicalBytes ?? 0,
    objects: d?.objects ?? 0,
    reserveBytes: d?.reserveBytes ?? 0,
  };
}

// WHY optional chaining on items itself (not just data): reading
// `.length` of a missing items crashed the whole app with
// "Cannot read properties of undefined" when storage_get answered
// without items (Befund B2, Stock.tsx former line 18/20).
export function catalogItems(d: CatalogData | undefined | null): CatalogRow[] {
  return d?.items ?? [];
}
