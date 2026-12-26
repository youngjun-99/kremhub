/** Kremer's K, small in the corner of the tile. */
const K = "M13 12h10v40H13zM27 36V24l12-12h12zM34.1 33.1 53 52H41L28.1 39.1z";

/** The KremHub mark: a container whose edges meet in a hub, signed with Kremer's K. */
export function KremhubMark({ size = 24 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true" focusable="false">
      <rect className="mark-tile" width="64" height="64" rx="14" />
      <g className="mark-line" transform="translate(-1 -2.5) scale(.9)">
        <path d="M32 9 52 20.5v23L32 55 12 43.5v-23z" strokeWidth="5.5" />
        <path d="M32 32v21M32 32 13.5 21.3M32 32l18.5-10.7" strokeWidth="5" />
        <circle className="mark-ink" cx="32" cy="32" r="8.5" stroke="none" />
      </g>
      <path className="mark-ink" transform="translate(43.5 44) scale(.36) translate(-8.5 -12) skewX(-8)" d={K} />
    </svg>
  );
}

export function Wordmark({ size = 32 }: { size?: number }) {
  return (
    <span className="flex items-center gap-2.5 text-[19px] font-semibold" translate="no">
      <KremhubMark size={size} />
      KremHub
    </span>
  );
}
