import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useState } from 'react';
import { call, type DashboardConfig, type Selection } from '../../api';
import type { InstrumentRow } from '../../views/types';
import { UtcRangePicker } from '../Common';
import { ContextHelp } from '../ContextHelp';
import { FieldPresence } from './FieldPresence';
import { InfoActions } from './InfoActions';
import { StockBar } from './StockBar';
import { SectionStatus, buildSectionRows } from './SectionStatus';
import { errLabel } from './file';
import {
  assetLabel, fieldLogicalName, outsideWindowBounds, resolveSnapshots,
  type CoverageItem, type FieldInfo, type QualityRow, type SnapshotInfo,
} from './model';
import { aggregatePresence } from './presence';
import { formatUtc } from './coverage';

export interface InfoCardProps {
  cfg: DashboardConfig;
  sel: Selection;
  patch: (p: Partial<Selection>) => void;
  instrument: InstrumentRow;
  capabilityId: string;
  onClose: () => void;
}

// Instrument-Infokarte (download-infokarte-plan §4/§4.1/§7): the single
// open card replaces the instrument row. Metadata, UTC range picker
// (single truth sel.rangeStart/End), stock bar, snapshot resolution and
// field definition vs. presence; Phase 3 actions mount below.
export function InfoCard({ cfg, sel, patch, instrument, capabilityId, onClose }: InfoCardProps) {
  const seriesId = instrument.instrumentId;
  const range = { start: sel.rangeStart, end: sel.rangeEnd };
  const [snapChoice, setSnapChoice] = useState('latest');
  const { baseAsset, quoteAsset, marketType, priceTick, minOrderAmount } = instrument;

  const snapshots = useQuery({
    queryKey: ['infocard', cfg.actorId, 'snapshots_list', seriesId],
    staleTime: 0,
    queryFn: ({ signal }) => call<{ items: SnapshotInfo[] }>(
      cfg, 'snapshots_list', { seriesId }, signal),
  });
  const cov = useQuery({
    queryKey: ['infocard', cfg.actorId, 'coverage_get', seriesId, range.start, range.end],
    staleTime: 0,
    queryFn: ({ signal }) => call<{ items: CoverageItem[] }>(cfg, 'coverage_get', {
      seriesIds: [seriesId], discoveryVersion: 'local', range,
    }, signal),
  });
  // WHY 5min staleTime: fields_list is a static provider catalog; explicit
  // refreshQueries() invalidations after load still refetch it immediately,
  // but reopening a card no longer waits on the catalog call.
  const fields = useQuery({
    queryKey: ['infocard', cfg.actorId, 'fields_list', capabilityId],
    staleTime: 300_000,
    queryFn: ({ signal }) => call<{ items: FieldInfo[] }>(cfg, 'fields_list', {
      capabilityId, discoveryVersion: 'local',
    }, signal),
  });

  const snapItems = useMemo(() => snapshots.data?.items ?? [], [snapshots.data]);
  const resolved = useMemo(
    () => resolveSnapshots(snapItems, range.start, range.end, snapChoice),
    [snapItems, range.start, range.end, snapChoice],
  );
  const pinnedId = resolved.ids.length > 0 && resolved.primary ? resolved.primary.snapshotId : '';

  // Keep global selection truthful for Chart/Analysis (single truth): the
  // card's resolved stand becomes sel.snapshotId. WHY only after the list
  // loaded: an initial deep-link snapshotId must not be wiped while the
  // list request is still pending.
  useEffect(() => {
    if (!snapshots.isSuccess) return;
    if (pinnedId !== sel.snapshotId) patch({ snapshotId: pinnedId });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [snapshots.isSuccess, pinnedId, sel.snapshotId]);

  const catalog = useMemo(() => fields.data?.items ?? [], [fields.data]);
  const fieldNames = useMemo(
    () => catalog.map((f) => fieldLogicalName(f.fieldId)).slice(0, 12),
    [catalog],
  );
  const namesKey = fieldNames.join(',');
  const quality = useQueries({
    queries: resolved.ids.map((id) => ({
      queryKey: ['infocard', cfg.actorId, 'quality_get', seriesId, id, range.start, range.end, namesKey] as const,
      enabled: fieldNames.length > 0,
      staleTime: 0,
      queryFn: ({ signal }: { signal: AbortSignal }) => call<{ rows: QualityRow[] }>(cfg, 'quality_get', {
        snapshotId: id, seriesIds: [seriesId], range, timeAxis: 'event',
        metricIds: ['field-missing'], fieldIds: fieldNames, groupBy: 'series',
      }, signal),
    })),
  });
  const qualityRows = quality.map((q) => q.data?.rows ?? []);
  const presence = aggregatePresence(qualityRows, fieldNames);
  // WHY guard on fieldNames: disabled useQueries entries stay
  // isPending=true forever and would freeze the loading label.
  const qPending = fieldNames.length > 0 && quality.some((q) => q.isPending);
  const qError = quality.find((q) => q.error)?.error;

  const qc = useQueryClient();
  // WHY Promise-Rückgabe (Fixplan §3): InfoActions wartet nach Jobende
  // auf die nachgelesenen Werte, statt verfrüht „fertig" zu melden.
  const refreshQueries = () => qc.invalidateQueries({ queryKey: ['infocard', cfg.actorId] });

  // WHY Abschnittszustände (Fixplan §1): jede Abfrage zeigt ihren eigenen
  // Zustand (laden/Fehler/veraltet/leer/bereit); ein stale-Abschnitt
  // sperrt die Aktionen, bis die Abfrage die Werte erneut bestätigt.
  // Ableitung selbst: buildSectionRows in SectionStatus.tsx (§1-Modulgrenze).
  const sectionRows = buildSectionRows({
    snapshots, snapshotsEmpty: snapshots.isSuccess && snapItems.length === 0,
    cov, coverageEmpty: cov.isSuccess && !cov.data?.items[0],
    fields, fieldsEmpty: fields.isSuccess && catalog.length === 0,
    qualityPending: qPending, qualityError: qError ?? null,
    qualityHasData: quality.some((q) => q.data !== undefined),
    qualityEmpty: resolved.ids.length === 0 || fieldNames.length === 0,
    qualityRefetch: () => { for (const q of quality) void q.refetch(); },
  });
  const staleReason = sectionRows.some((s) => s.state === 'stale')
    ? 'Anzeige ist veraltet (Abfrage fehlgeschlagen) — erst die betroffene Abfrage erneut versuchen.'
    : undefined;
  // WHY noRows: gültige Antwort ohne eine einzige gezählte Zeile ist
  // "Keine auswertbaren Zeilen", kein "unbekannt" je Feld (Fixplan §1/§2).
  const noRows = resolved.ids.length > 0 && !qPending && !qError
    && qualityRows.every((rows) => rows.every((r) => r.validCount === 0 && r.excludedCount === 0));
  const outsideBounds = snapshots.isSuccess && snapItems.length > 0 && resolved.ids.length === 0 && resolved.mode === 'latest'
    ? outsideWindowBounds(snapItems, range.start, range.end)
    : undefined;
  // WHY explicit capability gate: instruments_list is spot-only (bybit);
  // any other capability has no series mapping, so both actions stay
  // locked with the visible reason (plan §4.1, §10).
  const mappingReason = sel.providerId !== 'bybit'
    ? `Provider ${sel.providerId}: diese Liste führt nur Bybit-Spot-Instrumente.`
    : capabilityId !== 'bybit.spot.bars.pt1m'
      ? `Capability ${capabilityId || '—'}: Instrumente sind Spot-Bars PT1M (bybit.spot.bars.pt1m), keine Zuordnung.`
      : !instrument.instrumentId.startsWith('instr_spot_')
        ? `Instrument ${instrument.instrumentId}: keine Spot-Zuordnung in dieser Capability.`
        : undefined;

  const coverageItem = cov.data?.items[0];
  const standText = snapshots.isPending ? 'Laden …' : resolved.primary
    ? `${resolved.mode === 'latest' && resolved.ids.length > 1
      ? `${resolved.ids.length} Abschnitte · ` : ''}${resolved.primary.snapshotId} · ${formatUtc(resolved.primary.createdAt)}`
    : 'Kein gespeicherter Stand im Zeitraum';
  const fieldListText = catalog.length > 0 ? catalog.map((f) => fieldLogicalName(f.fieldId)).join(' ') : '—';

  return (
    <section
      aria-label={`Infokarte ${instrument.symbol}`}
      className="md-infocard"
      style={{
        display: 'grid', gap: 10, padding: 12, border: '1px solid var(--active)',
        borderRadius: 4, background: 'var(--surface-2)',
      }}
    >
      <div style={{ display: 'flex', gap: 8, alignItems: 'baseline', flexWrap: 'wrap' }}>
        <strong>{instrument.symbol}</strong>
        <span className="tabular">{instrument.instrumentId}</span>
        <span className="md-label">Status</span>
        <span className={instrument.status === 'Trading' ? '' : 'md-warn'}>{instrument.status === 'Trading' ? 'Handel aktiv' : instrument.status}</span>
        <span className="md-label">Version</span>
        <span className="tabular">{instrument.version}</span>
        <button className="md-btn" style={{ marginLeft: 'auto' }} onClick={onClose}>Infokarte schließen</button>
      </div>

      <div style={{ display: 'grid', gap: 2, fontSize: 12 }}>
        <div>
          <span className="md-context-row" style={{ display: 'inline-flex' }}><span className="md-label">Capability</span><ContextHelp topic="Capability">Dieses Kürzel beschreibt die Datenquelle. Bei bybit.spot.bars.pt1m steht spot für den Kassamarkt und PT1M für den Abstand von einer Minute. Das gewählte Instrument legt fest, welches Handelspaar du abfragst.</ContextHelp></span> <span className="md-value">{capabilityId || '—'}</span>
          <span> · </span>
          <span className="md-context-row" style={{ display: 'inline-flex' }}><span className="md-label">Datenstand</span><ContextHelp topic="Datenstand">Ein Datenstand hält fest, welche gespeicherten Abschnitte du auswertest. Wählst du einen älteren Stand, können später geladene Minuten im Bestand grün sein und im gewählten Export fehlen.</ContextHelp></span> <span className="md-value tabular">{standText}</span>
        </div>
        <div>
          <span className="md-context-row" style={{ display: 'inline-flex' }}><span className="md-label">Listing UTC</span><ContextHelp topic="Listing UTC">Zeitpunkt, ab dem dieses Paar am Handelsplatz gelistet war. Die Bybit-Spotliste liefert hier kein Startdatum. Die erste lokal gespeicherte Minute belegt nur, dass für diesen Zeitpunkt Daten vorliegen.</ContextHelp></span>{' '}
          {/* WHY Quellenhinweis genau hier (Fixplan §3): die Liste blendet
              die leere Spalte aus; die Karte nennt die Quelle einmal.
              Frühester lokaler Nachweis ist eine getrennte Angabe und
              wird nie als Listing ausgegeben. */}
          <span className="md-value">{instrument.listingEpoch || 'Kein bestätigter Handelsstart (Quelle: Bybit-Spotliste)'}</span>
          <span> · </span>
          <span className="md-label">Felder</span> <span className="md-value tabular">{fieldListText}</span>
        </div>
      </div>

      <div style={{ display: 'grid', gap: 5 }}>
        <div className="md-context-row">
          <strong>{marketType === 'crypto-spot' ? 'Krypto-Spotmarkt · Bybit' : marketType === 'forex-spot' ? 'Devisen-Kassamarkt' : 'Marktart nicht angegeben'}</strong>
          {marketType === 'crypto-spot' && (
            <ContextHelp topic="Krypto-Spotmarkt">Der Basiswert wird direkt gegen die Kurswährung gehandelt.
              Preis und Liquidität können sich je nach Handelsplatz unterscheiden. Dieses Instrument bezieht sich auf Bybit.</ContextHelp>
          )}
          {marketType === 'forex-spot' && (
            <ContextHelp topic="Devisen-Kassamarkt">Hier wird eine Währung gegen eine andere gehandelt.
              Die Geschäfte verteilen sich auf Banken, Broker und Handelsplätze. Kurse und Spreads können zwischen Anbietern abweichen.</ContextHelp>
          )}
        </div>
        {baseAsset && quoteAsset && (
          <span>{assetLabel(baseAsset)} ist der gehandelte Basiswert. Der Kurs gibt an, wie viel {assetLabel(quoteAsset)} eine Einheit {baseAsset} kostet.</span>
        )}
        {marketType === 'crypto-spot' && (
          <div className="md-context-row">
            <span>Volumen und Umsatz gelten für Bybit</span>
            <ContextHelp topic="Volumen und Umsatz am Handelsplatz">Das Volumen erfasst die auf Bybit gehandelte Menge{baseAsset ? ` in ${baseAsset}` : ''}.
              Der Umsatz drückt den Gegenwert{quoteAsset ? ` in ${quoteAsset}` : ' in der Kurswährung'} aus.
              Für Vergleiche mit anderen Quellen ist wichtig, welche Handelsplätze deren Zahlen abdecken.</ContextHelp>
          </div>
        )}
        {marketType === 'forex-spot' && (
          <div className="md-context-row">
            <span>Kein zentrales Gesamtvolumen</span>
            <ContextHelp topic="Volumen im Forex-Kassamarkt">Aufgrund des dezentralen Handels gibt es kein laufend erfasstes Gesamtvolumen aller Handelsplätze.
              Tick-Volumen zählt Preisaktualisierungen im jeweiligen Feed. Meldet eine Quelle Handelsvolumen, gilt es für ihren erfassten Markt.</ContextHelp>
          </div>
        )}
        {priceTick && (
          <div className="md-context-row">
            <span>Kleinster Preisschritt · {priceTick} {quoteAsset}</span>
            <ContextHelp topic="Kleinster Preisschritt">Bybit akzeptiert Orderpreise in Schritten dieser Größe.
              Das gibt vor, wie fein sich ein Limitpreis für dieses Instrument setzen lässt.</ContextHelp>
          </div>
        )}
        {minOrderAmount && (
          <div className="md-context-row">
            <span>Mindestwert einer Order · {minOrderAmount} {quoteAsset}</span>
            <ContextHelp topic="Mindestwert einer Order">Eine Order muss auf Bybit den angezeigten Gegenwert erreichen.
              Der Gegenwert ergibt sich aus dem Preis je Einheit multipliziert mit der Menge.</ContextHelp>
          </div>
        )}
      </div>

      <SectionStatus sections={sectionRows} />
      {resolved.note && <div className="md-warn" role="status">{resolved.note}</div>}
      {/* WHY einmal "Noch keine Daten gespeichert": leere, erfolgreiche
          Antwort gesondert behandeln (Fixplan §1) — die passende Aktion
          ist der Abruf unten, Felddefinitionen bleiben lesbar. */}
      {snapshots.isSuccess && snapItems.length === 0 && (
        <div className="md-warn" role="status">Noch keine Daten gespeichert — mit „Fehlende Daten laden“ unten abrufen.</div>
      )}
      {outsideBounds && (
        <div className="md-warn" role="status">
          Gespeicherte Stände: {formatUtc(outsideBounds.start)} – {formatUtc(outsideBounds.end)}.
          Zeitraum anpassen, um sie zu sehen.
        </div>
      )}
      {snapItems.length > 1 && (
        <label style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
          <span className="md-label">Datenstand wählen</span>
          <select aria-label="Datenstand" value={snapChoice} onChange={(e) => setSnapChoice(e.target.value)}>
            <option value="latest">Neuester Stand (automatisch)</option>
            {snapItems.map((s) => (
              <option key={s.snapshotId} value={s.snapshotId}>
                {s.snapshotId} · {formatUtc(s.createdAt)} · {formatUtc(s.start)}–{formatUtc(s.end)}
              </option>
            ))}
          </select>
        </label>
      )}

      <UtcRangePicker
        start={sel.rangeStart}
        end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => {
          // WHY reset to latest: a new window may have different valid
          // chunks; an explicit old stand must be re-chosen (plan §4.1).
          setSnapChoice('latest');
          patch({ rangeStart, rangeEnd });
        }}
      />

      <StockBar item={coverageItem} loading={cov.isPending} error={cov.error ? errLabel(cov.error) : undefined} />

      <FieldPresence
        fields={catalog}
        presence={presence}
        hasData={resolved.ids.length > 0}
        loading={fields.isPending || snapshots.isPending || qPending}
        error={fields.error ? errLabel(fields.error) : qError ? errLabel(qError) : undefined}
        sourceLabel={capabilityId || undefined}
        noRows={noRows}
      />

      <InfoActions
        cfg={cfg}
        seriesId={seriesId}
        capabilityId={capabilityId}
        mappingReason={mappingReason}
        staleReason={staleReason}
        range={range}
        snapChoice={snapChoice}
        resolved={resolved}
        coverage={coverageItem}
        catalog={catalog}
        refreshQueries={refreshQueries}
      />
    </section>
  );
}
