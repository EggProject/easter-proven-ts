export function described(value: {}): string {
  return value === null || value === undefined ? "impossible" : "value";
}
