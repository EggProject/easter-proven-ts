export function putTo(from: ReadonlyMap<number, number>, to: { set(key: number, value: number): unknown }): void {
  for (const [key] of from) { to.set(key + 1, 0); }
}
