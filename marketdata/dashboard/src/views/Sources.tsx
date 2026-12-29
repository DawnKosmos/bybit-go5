import { useEffect, useState } from 'react';
import { DataTable, StateBox, useOp } from '../components/Common';
import { InfoCard } from '../components/infocard/InfoCard';
import type { CapabilityRow, InstrumentRow, ViewProps } from './types';
import type { MaintenanceReport } from './MaintenanceTypes';

interface Caps { items: CapabilityRow[] }
interface Inst { items: InstrumentRow[] }

// Quellen und Märkte (05 + download-infokarte-plan §4): instrument list
// hosts the single open InfoCard. Clicking the instrument name opens or
// closes the card and sets seriesId as before; only one card is open at
// any time and the header carries only the provider.
export function SourcesView({ cfg, sel, patch }: ViewProps) {
  // WHY stable list keys: a selection patch (open card, snapshot resolve,
  // date change) must not refetch the live provider list (see queryKeys.ts);
  // 60s staleTime avoids repeating the live instruments call on quick
  // view remounts while capability changes still key and refetch normally.
  const opts = { stable: true, staleTime: 60_000 };
  const caps = useOp<Caps>(cfg, sel, 'capabilities_list', {}, true, opts);
  const inst = useOp<Inst>(cfg, sel, 'instruments_list', {
    capabilityId: sel.capabilityId, discoveryVersion: 'local',
  }, Boolean(sel.capabilityId), opts);
  const [search, setSearch] = useState('');
  const [openId, setOpenId] = useState('');
  // WHY reset on capability change: an open card belongs to the old
  // capability/series mapping and must not survive a parent switch.
  useEffect(() => { setOpenId(''); }, [sel.capabilityId]);
  const items = (inst.data?.items ?? []).filter((r) => r.symbol.toUpperCase().includes(search.toUpperCase()));
  const toggle = (r: InstrumentRow) => {
    if (openId === r.instrumentId) { setOpenId(''); return; }
    setOpenId(r.instrumentId);
    patch({ seriesId: r.instrumentId });
  };
  const head = (label: string, width: number) => (
    <div className="md-label" style={{ width, flexShrink: 0, padding: '6px 8px' }}>{label}</div>
  );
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
      <div className="md-label" style={{ textTransform: 'none' }}>
        Liste: Spot-Instrumente (bybit) · Live-Abruf über Provider · Capability {sel.capabilityId}
      </div>
      <StateBox query={inst} />
      {/* WHY custom non-virtualized list instead of DataTable: the open
          InfoCard is a variable-height accordion panel below its row; the
          fixed 32px virtualizer cannot host it (plan §4). */}
      <div
        className="tabular"
        style={{ maxHeight: 560, overflow: 'auto', border: '1px solid var(--line)' }}
        onKeyDown={(e) => { if (e.key === 'Escape' && openId) setOpenId(''); }}
      >
        <div className="md-table" style={{ position: 'sticky', top: 0, zIndex: 1, background: 'var(--surface)' }}>
          <div style={{ display: 'flex' }}>
            {head('Instrument', 220)}
            {head('Status', 110)}
            {head('Listing UTC', 180)}
            {head('Version', 80)}
          </div>
        </div>
        {items.map((r) => {
          const open = openId === r.instrumentId;
          const panelId = `infocard-panel-${r.instrumentId}`;
          return (
            <div key={r.instrumentId} className={`md-acc-item${open ? ' md-acc-open' : ''}`}>
              {/* WHY row stays mounted: triggering the card must keep the
                  clicked button in place (focus/scroll) and expand below
                  it; only the single open panel mounts InfoCard data. */}
              <div style={{ display: 'flex', alignItems: 'center', height: 34, borderBottom: '1px solid var(--line)' }}>
                <div style={{ width: 220, flexShrink: 0, padding: '0 8px' }}>
                  <button
                    className="md-btn"
                    aria-expanded={open}
                    aria-controls={panelId}
                    aria-current={r.instrumentId === sel.seriesId ? 'page' : undefined}
                    onClick={() => toggle(r)}
                  >
                    {r.symbol} <span aria-hidden="true">{open ? '▾' : '▸'}</span>
                  </button>
                </div>
                <div style={{ width: 110, flexShrink: 0, padding: '0 8px' }}>
                  <span className={r.status === 'bedient' ? '' : 'md-warn'}>{r.status}</span>
                </div>
                <div style={{ width: 180, flexShrink: 0, padding: '0 8px' }}>{r.listingEpoch ?? 'unbekannt'}</div>
                <div style={{ width: 80, flexShrink: 0, padding: '0 8px' }}>{r.version}</div>
              </div>
              <div id={panelId} className="md-acc-panel" role="region" aria-label={`Infokarte ${r.symbol}`}>
                <div className="md-acc-inner">
                  {open && (
                    <div style={{ padding: '8px 4px 10px' }}>
                      <InfoCard
                        cfg={cfg}
                        sel={sel}
                        patch={patch}
                        instrument={r}
                        capabilityId={sel.capabilityId}
                        onClose={() => setOpenId('')}
                      />
                    </div>
                  )}
                </div>
              </div>
            </div>
          );
        })}
      </div>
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
