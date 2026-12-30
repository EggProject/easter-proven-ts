export function filter(body: HTMLTableSectionElement, text: string): void {
  for (const row of body.rows) {
    row.hidden = !row.textContent.includes(text);
  }
}
