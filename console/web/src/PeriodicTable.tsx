import { KremistryMark } from "./brand";

// Periods 1 to 7, then the two rows set below the table. "." is an empty cell.
const ROWS = [
  "H . . . . . . . . . . . . . . . . He",
  "Li Be . . . . . . . . . . B C N O F Ne",
  "Na Mg . . . . . . . . . . Al Si P S Cl Ar",
  "K Ca Sc Ti V Cr Mn Fe Co Ni Cu Zn Ga Ge As Se Br Kr",
  "Rb Sr Y Zr Nb Mo Tc Ru Rh Pd Ag Cd In Sn Sb Te I Xe",
  "Cs Ba . Hf Ta W Re Os Ir Pt Au Hg Tl Pb Bi Po At Rn",
  "Fr Ra . Rf Db Sg Bh Hs Mt Ds Rg Cn Nh Fl Mc Lv Ts Og",
  ". . La Ce Pr Nd Pm Sm Eu Gd Tb Dy Ho Er Tm Yb Lu .",
  ". . Ac Th Pa U Np Pu Am Cm Bk Cf Es Fm Md No Lr .",
].map((row) => row.split(" "));

/** The periodic table with Kremer's K in the place of K. */
export function PeriodicTable() {
  return (
    <div className="periodic" aria-hidden="true" translate="no">
      {ROWS.flatMap((row, y) =>
        row.map((symbol, x) => {
          if (symbol === ".") return null;
          const style = { gridColumn: x + 1, gridRow: y + (y > 6 ? 2 : 1) };
          return symbol === "K" ? (
            <span key={symbol} className="periodic-k" style={style}>
              <KremistryMark />
            </span>
          ) : (
            <span key={symbol} className="periodic-cell" style={style}>
              {symbol}
            </span>
          );
        }),
      )}
    </div>
  );
}
