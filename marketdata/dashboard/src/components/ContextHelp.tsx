import { useId, useRef, type CSSProperties, type ReactNode } from 'react';

export function ContextHelp({ topic, children }: { topic: string; children: ReactNode }) {
  const id = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const pinned = useRef(false);
  const open = () => {
    if (panel.current && !panel.current.matches(':popover-open')) panel.current.showPopover();
  };
  const close = () => {
    pinned.current = false;
    panel.current?.hidePopover();
  };
  const anchor = { '--help-anchor': `--help-${id.replace(/[^\w-]/g, '')}` } as CSSProperties;
  return (
    <span className="md-help" style={anchor}
      onMouseEnter={open}
      onMouseLeave={() => { if (!pinned.current && document.activeElement !== trigger.current) close(); }}
      onBlur={() => { if (!pinned.current) close(); }}
      onKeyDown={(event) => {
        if (event.key === 'Escape' && panel.current?.matches(':popover-open')) {
          event.stopPropagation();
          close();
        }
      }}>
      <button ref={trigger} className="md-help-trigger" type="button" aria-label={`Hilfe zu ${topic}`}
        aria-describedby={id} onFocus={open}
        onClick={() => {
          if (pinned.current && panel.current?.matches(':popover-open')) close();
          else { pinned.current = true; open(); }
        }}>?</button>
      <div id={id} ref={panel} popover="auto" role="tooltip" className="md-help-panel"
        onToggle={(event) => { if (event.newState === 'closed') pinned.current = false; }}>
        <strong>{topic}</strong>
        <div>{children}</div>
      </div>
    </span>
  );
}
