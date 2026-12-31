import type { DashboardConfig, Selection } from '../api';

export interface ViewProps { cfg: DashboardConfig; sel: Selection; patch: (p: Partial<Selection>) => void }

export interface InstrumentRow {
  instrumentId: string; symbol: string; status: string; listingEpoch?: string; version: number;
  marketType?: 'crypto-spot' | 'forex-spot';
  baseAsset?: string; quoteAsset?: string; priceTick?: string; minOrderAmount?: string;
}
// WHY Inventar-Felder (Provider-Plan P2/§4.3): Capability-Auswahl zeigt
// Status + disabledReason aus capabilities_list; bestehende Felder
// bleiben kompatibel.
export interface CapabilityRow {
  capabilityId: string; providerId: string; status: string; description?: string;
  accessStatus?: string; disabledReason?: string;
  family?: string; market?: string; transport?: string;
  pipelineEnabled?: boolean; liveStatus?: string;
}
export interface JobRow {
  jobId: string; state: string; kind: string; version: number; created_at?: string;
  checkpoint?: string; error?: string;
}
// WHY backend shape (app.ObjectInfo json: hash/bytes/kind): the former
// objectKind/nbytes fields never existed in storage_get/catalog_list
// answers, so the stock table rendered '—' everywhere (Befund B2).
export interface CatalogRow {
  hash?: string; bytes?: number; kind?: string;
}
export interface QualityRow {
  seriesId: string; metricId: string; metricVersion: number; value: string | number | null;
  unit: string; reason?: string | null;
}
export interface DeletePlanData {
  planId: string; planHash: string; logicalBytes: number; freeableBytes: number;
  children: string[]; pins: string[]; blocked: string[];
}

export interface ChartSeries {
  seriesId: string; unit: string; raster: string; gapMask: string[]; partialMask: string[];
  provisionalMask: string[]; points: { time: string; open?: string; high?: string; low?: string; close?: string; volume?: string }[];
}
