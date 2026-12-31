export function build(rows: readonly (readonly string[])[]): HTMLTableElement {
  const table = document.createElement("table");
  for (const row of rows) {
    const line = table.insertRow();
    for (const cell of row) {
      line.insertCell().textContent = cell;
    }
  }
  return table;
}
