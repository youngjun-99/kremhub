/** The Kremhub mark: Kremer's K, one arm painted safety yellow. */
export function KremhubMark({ size = 24 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="8 9 46 46" aria-hidden="true" focusable="false">
      <g transform="translate(4.5 0) skewX(-8)">
        <path className="mark-stem" d="M13 12h10v40H13z" />
        <path className="mark-arm" d="M27 36V24l12-12h12z" />
        <path className="mark-stem" d="M34.1 33.1 53 52H41L28.1 39.1z" />
      </g>
    </svg>
  );
}
