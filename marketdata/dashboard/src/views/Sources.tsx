import { useState } from 'react';
import { DataTable, StateBox, useOp } from '../components/Common';
import type { CapabilityRow, InstrumentRow, ViewProps } from './types';
import type { MaintenanceReport } from './MaintenanceTypes';

interface Caps { items: CapabilityRow[] }
interface Inst { items: InstrumentRow[] }

// Quellen und Märkte (05): cascading selection, no free provider text;
// explicit refresh and coverage navigation.
export function SourcesView({ cfg, sel, patch }: ViewProps) {
  const caps = useOp<Caps>(cfg, sel, 'capabilities_list', {});
  const inst = useOp<Inst>(cfg, sel, 'instruments_list', {
    capabilityId: sel.capabilityId, discoveryVersion: 'local',
  }, Boolean(sel.capabilityId));
  const [search, setSearch] = useState('');
  const items = (inst.data?.items ?? []).filter((r) => r.symbol.toUpperCase().includes(search.toUpperCase()));
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
        <span className="md-label">Quellen</span>
        <StateBox query={caps} empty={!caps.data?.items.length} />
        <select aria-label="capability" value={sel.capabilityId} onChange={(e) => patch({ capabilityId: e.target.value, seriesId: '' })}>
          {(caps.data?.items ?? []).map((c) => (
            <option key={c.capabilityId} value={c.capabilityId}>{c.capabilityId} · {c.status}</option>
          ))}
        </select>
        <input aria-label="instrument-search" placeholder="Instrument filtern" value={search} onChange={(e) => setSearch(e.target.value)} />
      </div>
      <DataTable<InstrumentRow> rows={items} columns={[
        { key: 'symbol', header: 'Instrument', render: (r) => <button className="md-btn" aria-current={r.instrumentId === sel.seriesId ? 'page' : undefined}
            onClick={() => patch({ seriesId: r.instrumentId })}>{r.symbol}</button> },
        { key: 'status', header: 'Status', render: (r) => <span className={r.status === 'bedient' ? '' : 'md-warn'}>{r.status}</span> },
        { key: 'listing', header: 'Listing UTC', render: (r) => r.listingEpoch ?? '—' },
        { key: 'version', header: 'Version', render: (r) => r.version },
      ]} />
      <div className="md-label">Status je Fähigkeit: bedient / offen / blockiert. Live-Status bleibt NOT_RUN ohne genehmigte Probe.</div>
    </div>
  );
}

// Wartung (05): Dokumentationsdiff, Befunde, Diagnose, Reparaturvorschlag.
export function MaintenanceView({ cfg, sel }: ViewProps) {
  const reports = useOp<{ reports: MaintenanceReport[] }>(cfg, sel, 'maintenance_get', {
    capabilityId: sel.capabilityId,
  });
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <div className="md-label">Wartung · {sel.capabilityId} · lokale Befunde ohne Providerkontakt</div>
      <StateBox query={reports} empty={!reports.data?.reports.length} />
      <DataTable<MaintenanceReport> rows={reports.data?.reports ?? []} columns={[
        { key: 'at', header: 'Zeit', render: (r) => r.createdAt },
        { key: 'class', header: 'Klasse', render: (r) => r.classification },
        { key: 'evidence', header: 'Belege', render: (r) => r.evidenceIds.join(', ') },
        { key: 'desc', header: 'Befund', render: (r) => r.description, width: 320 },
      ]} />
    </div>
  );
}
