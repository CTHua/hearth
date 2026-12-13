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
    return <p className="rounded-2xl border border-dashed border-line-2 px-4 py-3 text-muted">{empty}</p>;
  }
  return (
    <div className="overflow-x-auto rounded-2xl border border-line bg-raised">
      <table className="w-full border-collapse text-left">
        <thead>
          <tr className="border-b border-line bg-surface">
            {headers.map((header, i) => (
              <th
                key={i}
                className="whitespace-nowrap px-4 py-2.5 text-[12px] font-medium text-muted"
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
              className={`border-b border-line last:border-b-0 ${row.variant === "group" ? "bg-surface" : ""}`}
            >
              {row.cells.map((cell, i) => (
                <td key={i} className="px-4 py-2.5 align-top">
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
