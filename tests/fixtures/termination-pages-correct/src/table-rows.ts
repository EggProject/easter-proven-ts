export function texts(table: HTMLTableElement): string[] {
  const all: string[] = [];
  for (const row of table.rows) {
    for (const cell of row.cells) {
      all.push(cell.textContent);
    }
  }
  return all;
}
