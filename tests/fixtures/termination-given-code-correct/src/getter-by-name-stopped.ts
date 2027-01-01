export function byName(from: readonly string[], prices: Readonly<Record<string, number>>): number {
  let last = 0;
  for (const name of from) { last = prices[name] ?? 0; }
  return last;
}
