import type { ReactNode } from "react";

export interface DataRow {
  key: string;
  cells: ReactNode[];
  /** Group title rows are drawn with a tinted background. */
  variant?: "plain" | "group";
}

export interface DataTableProps {
  headers: string[];
  rows: DataRow[];
  /** Shown in place of the rows when there are none. */
  empty?: ReactNode;
}

export default function DataTable({ headers, rows, empty }: DataTableProps) {
  if (rows.length === 0 && empty !== undefined) {
    return <p className="rounded-md border border-dashed border-neutral-200 px-3 py-2.5 text-neutral-500">{empty}</p>;
  }
  return (
    <div className="overflow-x-auto rounded-md border border-neutral-200 bg-white">
      <table className="w-full border-collapse text-left">
        <thead>
          <tr className="border-b border-neutral-200 bg-neutral-50">
            {headers.map((header, i) => (
              <th
                key={i}
                className="whitespace-nowrap px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-neutral-500"
              >
                {header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.key}
              className={`border-b border-neutral-100 last:border-b-0 ${row.variant === "group" ? "bg-neutral-50/70" : ""}`}
            >
              {row.cells.map((cell, i) => (
                <td key={i} className="px-3 py-1.5 align-top">
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
