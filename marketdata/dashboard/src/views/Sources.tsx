import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { DataTable, StateBox, useOp } from '../components/Common';
import {
  adjustScrollTop, nextOpenId, rowElementId,
} from '../components/infocard/accordion';
import { InfoCard } from '../components/infocard/InfoCard';

import type { InstrumentRow, ViewProps } from './types';
import { useCapabilitySelection } from './useCapabilitySelection';
import type { MaintenanceReport } from './MaintenanceTypes';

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
  // WHY Inventar-Hook (P2): Providerliste und Capability-Auswahl kommen
  // aus capabilities_list; der Providerwechsel setzt Capability/Serie/
  // Snapshot konsistent zurück (§4.3/§4.5).
  const capSel = useCapabilitySelection(cfg, sel, patch);
  const caps = capSel.caps;
  const inst = useOp<Inst>(cfg, sel, 'instruments_list', {
    providerId: sel.providerId, capabilityId: sel.capabilityId, discoveryVersion: 'local',
  }, Boolean(sel.capabilityId) && !capSel.disabledReason, opts);
  const [search, setSearch] = useState('');
  const [openId, setOpenId] = useState('');
  const scrollRef = useRef<HTMLDivElement>(null);
  // WHY anchor ref: capture scrollTop and the clicked row's viewport top
  // before state change, restore after commit so opening/closing/swapping
  // a card never jumps the list scroll position.
  const anchor = useRef<{ scrollTop: number; rowTop: number; id: string } | null>(null);
  // WHY reset on capability change: an open card belongs to the old
  // capability/series mapping and must not survive a parent switch.
  useEffect(() => { setOpenId(''); }, [sel.capabilityId]);
  const items = (inst.data?.items ?? []).filter((r) => r.symbol.toUpperCase().includes(search.toUpperCase()));
  // WHY anyListing (Fixplan §3): die Listing-Spalte wird nur gezeigt,
  // wenn mindestens eine Zeile einen belegten Handelsstart trägt.
  const anyListing = items.some((r) => Boolean(r.listingEpoch));
  const captureAnchor = (instrumentId: string) => {
    const box = scrollRef.current;
    if (!box) return;
    const row = document.getElementById(rowElementId(instrumentId));
    const rowTop = row ? row.getBoundingClientRect().top - box.getBoundingClientRect().top : 0;
    anchor.current = { scrollTop: box.scrollTop, rowTop, id: instrumentId };
  };
  useLayoutEffect(() => {
    const box = scrollRef.current;
    const a = anchor.current;
    if (!box || !a) return;
    anchor.current = null;
    if (openId !== '' && openId === a.id) {
      // WHY compensate row delta: if a previously open card above this row
      // collapsed in the same toggle, keep the clicked row visually fixed.
      const row = document.getElementById(rowElementId(a.id));
      const afterTop = row ? row.getBoundingClientRect().top - box.getBoundingClientRect().top : a.rowTop;
      box.scrollTop = adjustScrollTop(a.rowTop, afterTop, a.scrollTop);
    } else {
      box.scrollTop = a.scrollTop;
    }
  }, [openId]);
  const toggle = (r: InstrumentRow) => {
    captureAnchor(r.instrumentId);
    const next = nextOpenId(openId, r.instrumentId);
    setOpenId(next);
    if (next) patch({ seriesId: r.instrumentId });
  };
  const closeCard = (instrumentId: string) => {
    captureAnchor(instrumentId);
    setOpenId('');
  };
  const head = (label: string, width: number) => (
    <div className="md-label" style={{ width, flexShrink: 0, padding: '6px 8px' }}>{label}</div>
  );
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <span className="md-label">Quellen</span>
        <StateBox query={caps} empty={!caps.data?.items.length} />
        <select aria-label="provider" value={sel.providerId} onChange={(e) => capSel.setProvider(e.target.value)}>
          {capSel.rows.length === 0 && <option value={sel.providerId}>{sel.providerId || '—'}</option>}
          {[...new Set(capSel.rows.map((c) => c.providerId))].map((p) => (
            <option key={p} value={p}>{p}</option>
          ))}
        </select>
        <select aria-label="capability" value={sel.capabilityId} onChange={(e) => patch({ capabilityId: e.target.value, seriesId: '', snapshotId: '' })}>
          {capSel.providerCaps.map((c) => (
            <option key={c.capabilityId} value={c.capabilityId}>
              {c.capabilityId} · {c.status}{c.accessStatus ? ` · ${c.accessStatus}` : ''}
            </option>
          ))}
        </select>
        <input aria-label="instrument-search" placeholder="Instrument filtern" value={search} onChange={(e) => setSearch(e.target.value)} />
      </div>
      {/* WHY sichtbarer Sperrgrund (P2/§4.3): nicht ausführbare
          Capabilities zeigen Access-/Pipeline-Grund, kein stiller Abruf. */}
      {capSel.disabledReason && <div className="md-warn" role="alert">{capSel.disabledReason}</div>}
      <div className="md-label" style={{ textTransform: 'none' }}>
        Liste: {sel.providerId || '—'} · Live-Abruf über Provider · Capability {sel.capabilityId || '—'}
      </div>
      <StateBox query={inst} />
      {/* WHY custom non-virtualized list instead of DataTable: the open
          InfoCard is a variable-height accordion panel below its row; the
          fixed 32px virtualizer cannot host it (plan §4). */}
      <div
        ref={scrollRef}
        className="tabular"
        style={{ maxHeight: 560, maxWidth: '100%', overflow: 'auto', border: '1px solid var(--line)', overflowAnchor: 'none' }}
        onKeyDown={(e) => { if (e.key === 'Escape' && openId) closeCard(openId); }}
      >
        <div className="md-table" style={{ position: 'sticky', top: 0, zIndex: 1, background: 'var(--surface)' }}>
          <div style={{ display: 'flex' }}>
            {head('Instrument', 220)}
            {head('Status', 110)}
            {/* WHY Spalte nur bei belegtem Wert (Fixplan §3): eine durchweg
                leere Listing-Spalte verdeckt nur; der Quellenhinweis
                steht einmal in der geöffneten Karte. */}
            {anyListing && head('Listing UTC', 180)}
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
              <div
                id={rowElementId(r.instrumentId)}
                style={{ display: 'flex', alignItems: 'center', height: 34, borderBottom: '1px solid var(--line)' }}
              >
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
                {anyListing && (
                  <div style={{ width: 180, flexShrink: 0, padding: '0 8px' }}>{r.listingEpoch ?? 'Kein Datum vom Handelsplatz'}</div>
                )}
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
                        onClose={() => closeCard(r.instrumentId)}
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
