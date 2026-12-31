import { useState } from 'react';
import { call } from '../api';
import { DataTable, StateBox, useOp } from '../components/Common';
import { catalogItems, storageTotals, type CatalogData, type StorageData } from './storage';
import type { CatalogRow, DeletePlanData, ViewProps } from './types';

// Bestand und Qualität (05): hierarchy raw → events → features →
// datasets, sizes/hashes/dependencies; finding links into chart/curation.
// WHY two operations (Befund B2): storage_get answers only the totals
// card {logicalBytes, objects, reserveBytes} (app.StorageResult) and
// has no items; the object rows come from catalog_list. Reading
// items/length off the storage answer crashed this view to a white
// screen — the regression is pinned in tests/storage.test.mjs.
export function StockView({ cfg, sel, onNavigate }: ViewProps & { onNavigate: (v: string) => void }) {
  const store = useOp<StorageData>(cfg, sel, 'storage_get', {});
  const catalog = useOp<CatalogData>(cfg, sel, 'catalog_list', {});
  const totals = storageTotals(store.data);
  const items = catalogItems(catalog.data);
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <div className="md-label">Bestandshierarchie · Roh → Events → Features → Datasets</div>
      <div style={{ display: 'flex', gap: 12 }} className="tabular" role="status" aria-label="Speichersummen">
        <span>Logisch {totals.logicalBytes.toLocaleString('de-DE')} B</span>
        <span>Objekte {totals.objects.toLocaleString('de-DE')}</span>
        <span>Reserve {totals.reserveBytes.toLocaleString('de-DE')} B</span>
      </div>
      <StateBox query={catalog} empty={!items.length} />
      <DataTable<CatalogRow> rows={items} columns={[
        { key: 'kind', header: 'Ebene', render: (r) => r.kind ?? '—' },
        { key: 'hash', header: 'Hash', render: (r) => r.hash ?? '—', width: 260 },
        { key: 'bytes', header: 'Bytes', render: (r) => r.bytes ?? '—' },
        { key: 'op', header: 'Befund', render: () => (
          <span style={{ display: 'inline-flex', gap: 4 }}>
            <button className="md-btn" onClick={() => onNavigate('chart')}>Chart</button>
            <button className="md-btn" onClick={() => onNavigate('curation')}>Kuration</button>
          </span>
        ), width: 180 },
      ]} />
    </div>
  );
}

// Verwaltung (05): sizes, reservations, deletion preview; actual
// operator approval strictly outside this channel (03/09 R3).
export function AdminView({ cfg }: ViewProps) {
  const [objectId, setObjectId] = useState('');
  const [plan, setPlan] = useState<DeletePlanData | null>(null);
  const [msg, setMsg] = useState('');
  const preview = async () => {
    setMsg(''); setPlan(null);
    if (!objectId) { setMsg('Objekt-ID erforderlich'); return; }
    try {
      setPlan(await call<DeletePlanData>(cfg, 'delete_preview', { objectIds: [objectId], expectedVersions: [1] }));
    } catch (e) { setMsg(e instanceof Error ? e.message : String(e)); }
  };
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <div className="md-label">Verwaltung · Löschvorschau (Bestätigung ausschließlich im getrennten Betreiberkanal)</div>
      <div style={{ display: 'flex', gap: 8 }}>
        <input aria-label="object-id" placeholder="Objekthash" value={objectId} onChange={(e) => setObjectId(e.target.value)} />
        <button className="md-btn" onClick={preview}>Wirkung prüfen</button>
      </div>
      {msg && <div className="md-err" role="alert">{msg}</div>}
      {plan && (
        <div style={{ display: 'grid', gap: 6 }}>
          <div className="md-warn">Plan {plan.planId} · {plan.logicalBytes} logische Bytes · {plan.freeableBytes} freigebbar</div>
          <div>Kinder: {plan.children.length} · Pins: {plan.pins.length} · Blockiert: {plan.blocked.join(', ') || 'keine'}</div>
          <div className="md-label">Die Löschfreigabe erfordert eine getrennte OS-Betreiberidentität; aus dieser Ansicht ist sie gesperrt.</div>
        </div>
      )}
    </div>
  );
}
