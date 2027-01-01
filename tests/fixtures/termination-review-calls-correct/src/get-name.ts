const table: { total: number; "get total": () => number } = { total: 1, "get total": (): number => total() };
export function total(): number { return table.total; }
export function read(): number { return table["get total"](); }
