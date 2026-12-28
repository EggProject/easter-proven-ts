export function madeByCallback(from: string[][]): void {
  const result = new Map<string, string[]>();
  result.set("a", ["x"]);
  result.forEach((one: string[]): void => {
    from.push(one);
  });
  for (const values of from) {
    for (const value of values) {
      const names = result.get("a") ?? [];
      names.push(value);
    }
  }
}
export const probe = (): void => madeByCallback([]);
