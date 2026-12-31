// Inventar-Auswahl-Hook für Quellenansicht (Provider-Plan P2), ausgelagert
// aus Sources.tsx (Modularisieren statt kürzen, coding-best-practice §1).
// WHY eigener Hook: Query-Abruf + Ableitung der Capability-Auswahl
// sind von der Listen-/Akkordeon-Darstellung getrennt und testbar.
import { useQuery } from '@tanstack/react-query';
import { type DashboardConfig, type Selection, call } from '../api';
import {
  capabilityDisabledReason, capabilitiesOf, firstExecutableBars,
  type CapabilityRow,
} from '../capabilitySelection';

export function useCapabilitySelection(cfg: DashboardConfig, sel: Selection, patch: (p: Partial<Selection>) => void) {
  const caps = useQuery<{ items: CapabilityRow[] }>({
    queryKey: ['sources-capabilities', cfg.actorId],
    queryFn: ({ signal }) => call(cfg, 'capabilities_list', {}, signal),
  });
  const rows = caps.data?.items ?? [];
  const providerCaps = capabilitiesOf(rows, sel.providerId);
  const active = rows.find((r) => r.capabilityId === sel.capabilityId);
  const disabledReason = active ? capabilityDisabledReason(active) : undefined;
  const executable = providerCaps.some((c) => !capabilityDisabledReason(c));
  return {
    caps, rows, providerCaps, active, disabledReason, executable,
    setProvider: (providerId: string) => {
      const first = firstExecutableBars(capabilitiesOf(rows, providerId))
        ?? capabilitiesOf(rows, providerId)[0];
      patch({ providerId, capabilityId: first?.capabilityId ?? '', seriesId: '', snapshotId: '' });
    },
  };
}
