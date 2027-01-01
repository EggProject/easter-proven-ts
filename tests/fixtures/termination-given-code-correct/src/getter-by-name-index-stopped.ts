export function byName(from: readonly string[], prices: Readonly<Record<string, number>>, name: string): number {
  let last = 0;
  for (let index = 0; index < from.length; index++) { last = prices[name] ?? 0; }
  return last;
}
