// WHY pure accordion/scroll helpers: single-open state transitions and the
// scroll-anchor math are unit-tested deterministically with node --test
// without a DOM. Siehe tests/accordion.test.mjs.

// Clicking the open row closes its card; clicking another row opens that
// row and (because only one card may be open) closes the previous one.
export function nextOpenId(current: string, clicked: string): string {
  return current === clicked ? '' : clicked;
}

export function rowElementId(instrumentId: string): string {
  return `infocard-row-${instrumentId}`;
}

export function clampScrollTop(value: number): number {
  return Math.max(0, Math.round(value));
}

// Keep the clicked row at the same viewport offset when a previous card
// above it collapses in the same toggle. With no row movement the result
// is exactly the captured scrollTop (no auto-scroll, no jump).
export function adjustScrollTop(
  beforeRowTop: number, afterRowTop: number, beforeScrollTop: number,
): number {
  return clampScrollTop(beforeScrollTop + (afterRowTop - beforeRowTop));
}
