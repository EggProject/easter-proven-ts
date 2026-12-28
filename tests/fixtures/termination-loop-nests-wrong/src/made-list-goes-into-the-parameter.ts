export function madeListGoesIntoTheParameter(from: Map<string, string[]>): void {
  const result = new Map<string, string[]>();
  for (const [name, values] of from) {
    for (const value of values) {
      const names = result.get("a") ?? [name];
      names.push(value);
      result.set("a", names);
      from.set(name + "b", names);
    }
  }
}
export const probe = (): void => madeListGoesIntoTheParameter(new Map([["a", ["x"]]]));
