export function copyTo(from: ReadonlySet<number>, to: { add(value: number): unknown }): void {
  for (const value of from) { to.add(value + 1); }
}
