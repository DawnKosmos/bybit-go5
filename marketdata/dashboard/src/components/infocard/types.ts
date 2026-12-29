import type { RangeParam } from './model';

export interface PlanSeries {
  seriesId: string; reusable?: RangeParam[]; missing?: RangeParam[]; fetch?: RangeParam[];
  unclear?: RangeParam[]; observed: number; expected: number;
}

export interface FetchPlanResp {
  planId: string; planHash: string; feasible: boolean; estimatedRequests: number;
  estimatedRows: number; estimatedBytes: number; warnings?: string[];
  series?: PlanSeries[]; expiresAt?: string;
}

export interface JobResp {
  jobId: string; state: string; error?: string;
  payload?: { artifactHash?: string; bytes?: number };
}

export interface PreviewResp {
  planId: string; planHash: string; profile: string; rows: number;
  estimatedBytes: number; fingerprint: string; qualityDecision: string; contentHash: string;
}

export interface DownloadResp {
  artifactId: string; fileName: string; sha256: string; size: number; contentBase64: string;
}
