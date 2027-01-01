export function invert(from: ReadonlyMap<string, readonly string[]>): number {
  const result = new Map<string, string[]>();
  for (const [name, values] of from) {
    for (const value of values) {
      const names = result.get(value);
      if (names === undefined) {
        result.set(value, [name]);
      } else {
        names.push(name);
      }
    }
  }
  return result.size;
}
export const probe = (): unknown => invert(new Map([["a", ["x", "y"]]]));
