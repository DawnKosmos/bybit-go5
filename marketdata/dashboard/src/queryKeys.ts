import type { DashboardConfig, Selection } from './api';

// WHY pure key module: query keys are unit-tested directly with node --test
// (TypeScript strip-only), so they must not live beside runtime classes with
// parameter properties (api.ts ApiError).
export function queryKey(
  cfg: DashboardConfig,
  s: Selection,
  op: string,
  extra: unknown[] = [],
): readonly unknown[] {
  // WHY: any selection change yields a new key so TanStack Query never
  // reuses stale results from a different parent/axis/raster/recipe.
  return [cfg.actorId, s.snapshotId, s.seriesId, s.capabilityId, s.rangeStart, s.rangeEnd,
    s.timeAxis, s.raster, s.recipeVersion, op, ...extra] as const;
}

// WHY separate list query key: instruments_list and capabilities_list are
// keyed only by their explicit inputs (actor + op + params). The selection
// key carries seriesId/snapshotId/range, so patching the selection (open
// card, snapshot resolve, date change) used to refetch the live provider
// list, blanking the list and collapsing the scroll view.
export function listQueryKey(
  cfg: { actorId: string },
  op: string,
  params: Record<string, unknown>,
) {
  return ['list-op', cfg.actorId, op, params] as const;
}
