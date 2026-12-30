export class Store { readonly rows: number[]; constructor(rows: number[]) { this.rows = rows; } each(visit: (value: number) => void): void { for (const row of this.rows) { visit(row); } } }
