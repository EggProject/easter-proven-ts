export function madeMapTakenFrom(from: Map<string, string[]>): void {
  const result = new Map<string, string[]>(from);
  for (const [, values] of from) {
    for (const value of values) {
      const names = result.get("a");
      if (names === undefined) {
        result.set("a", [value]);
      } else {
        names.push(value);
      }
    }
  }
}
export const probe = (): void => madeMapTakenFrom(new Map([["a", ["x"]]]));
