/** The strokes of Kremer's K, drawn in a 46 by 46 box. */
function KremerK() {
  return (
    <g transform="translate(4.5 0) skewX(-8)">
      <path d="M13 12h10v40H13zM27 36V24l12-12h12zM34.1 33.1 53 52H41L28.1 39.1z" />
    </g>
  );
}

/** The Kremistry mark: Kremer's K on an element tile. */
export function KremistryMark({ size = 24 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true" focusable="false">
      <rect className="mark-tile" width="64" height="64" rx="8" />
      <g className="mark-k" transform="translate(9.4 8.2) scale(.74)">
        <KremerK />
      </g>
    </svg>
  );
}

export function Wordmark({ size = 28 }: { size?: number }) {
  return (
    <span className="flex items-center gap-2.5 text-[17px] font-semibold" translate="no">
      <KremistryMark size={size} />
      Kremistry
    </span>
  );
}
