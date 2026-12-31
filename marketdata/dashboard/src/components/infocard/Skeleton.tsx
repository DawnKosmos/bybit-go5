// WHY skeleton primitives: the accordion card shell must be visible
// immediately on open (no blank "Laden" box), while data queries stay
// lazy and only run for the single open card. Styles live in theme.css
// (.md-skel) so light/dark tokens and prefers-reduced-motion apply.
export function SkeletonLine({
  height = 12, width = '100%',
}: { height?: number; width?: number | string }) {
  return <div className="md-skel" style={{ height, width }} aria-hidden="true" />;
}
