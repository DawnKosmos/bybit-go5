// Reine Auswahl- und Freigabeableitung für das dynamische
// Provider-/Capability-Inventar (Provider-Adapter-Plan P2, §4.3/§4.5).
// WHY eigenes Modul statt Logik in App.tsx/Sources.tsx: alle Regeln
// (Deep-Link vs. Default, Providerwechsel, Sperrung bei fehlendem
// Zugang) sind zustandslos und erhalten deterministische Tests.
import type { Selection } from './api';

export interface CapabilityRow {
  capabilityId: string;
  providerId: string;
  status: string;
  // WHY accessStatus/disabledReason (09-Vertrag, P1): Anzeige und
  // Freigabe lesen denselben Grund — keine stillen Fallbacks.
  accessStatus?: string;
  disabledReason?: string;
  family?: string;
  market?: string;
  transport?: string;
  pipelineEnabled?: boolean;
  liveStatus?: string;
}

export function providerIds(rows: CapabilityRow[]): string[] {
  const set = new Set<string>();
  for (const r of rows) if (r.providerId) set.add(r.providerId);
  return [...set].sort();
}

export function capabilitiesOf(rows: CapabilityRow[], providerId: string): CapabilityRow[] {
  return rows.filter((r) => r.providerId === providerId);
}

// WHY execution gate (P2/§4.5): eine Capability ist nur startfähig,
// wenn Umsetzung, Zugang und Pipeline-Eignung passen. Fehlt etwas,
// bleibt der Grund sichtbar und die Fetch-Aktion gesperrt.
export function capabilityDisabledReason(c: CapabilityRow): string | undefined {
  if (c.accessStatus === 'access_required') return c.disabledReason || 'Zugang erforderlich';
  if (c.accessStatus === 'blocked') return c.disabledReason || 'Capability blockiert';
  if (c.status === 'blocked') return c.disabledReason || 'Capability blockiert';
  if (!c.pipelineEnabled) return c.disabledReason || 'Adapter-Capability ohne aktive Fetch-Pipeline';
  return undefined;
}

// firstExecutableBars wählt die erste ausführbare Bars-Capability in
// Inventarreihenfolge (P2/§4.5). WHY keine Default-Literale: bei
// gesetzter Registry kommt die Auswahl ausschließlich aus dem Inventar.
export function firstExecutableBars(rows: CapabilityRow[]): CapabilityRow | undefined {
  return rows.find((r) => r.family === 'bars' || r.capabilityId.includes('.bars.')
    ? !capabilityDisabledReason(r)
    : false);
}

// resolveSelection: gültiger Deep-Link gewinnt; sonst erste ausführbare
// Bars-Capability. Ein ungültiger Deep-Link wird nie still auf bybit
// zurückgesetzt, sondern behält die gemeldete Auswahl samt Sperrgrund.
export function resolveSelection(sel: Selection, rows: CapabilityRow[]): Selection {
  if (rows.length === 0) return sel;
  const exact = rows.find((r) => r.capabilityId === sel.capabilityId
    && (sel.providerId === '' || r.providerId === sel.providerId));
  if (exact) {
    return { ...sel, providerId: exact.providerId, capabilityId: exact.capabilityId };
  }
  const fallback = firstExecutableBars(rows)
    ?? rows.find((r) => !capabilityDisabledReason(r))
    ?? rows[0];
  if (!fallback) return sel;
  return { ...sel, providerId: fallback.providerId, capabilityId: fallback.capabilityId,
    seriesId: '', snapshotId: '' };
}

export function onProviderChange(sel: Selection, providerId: string, rows: CapabilityRow[]): Selection {
  const caps = capabilitiesOf(rows, providerId);
  const first = firstExecutableBars(caps) ?? caps[0];
  return {
    ...sel,
    providerId,
    capabilityId: first?.capabilityId ?? '',
    seriesId: '',
    snapshotId: '',
  };
}
