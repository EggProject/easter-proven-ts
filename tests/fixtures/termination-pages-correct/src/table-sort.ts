export function sort(body: HTMLTableSectionElement): void {
  const rows = Array.from(body.rows);
  rows.sort((left: HTMLTableRowElement, right: HTMLTableRowElement): number =>
    left.textContent.localeCompare(right.textContent),
  );
  for (const row of rows) {
    body.append(row);
  }
}
