export function clear(table: HTMLTableElement): void {
  while (table.rows.length > 1) {
    table.deleteRow(1);
  }
}
