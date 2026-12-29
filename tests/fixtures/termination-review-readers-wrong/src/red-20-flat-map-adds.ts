const rows = new Set([1]);
function partsOf(row: number): number[] {
  rows.add(row + 1);
  return [row];
}
function all(): number[] {
  return [...rows.values().flatMap(partsOf)];
}
all();

export {};
