// A loop fills a list beside a class of the project that extends Map.
class Table extends Map<string, number> {
  public override get(key: string): number {
    return super.get(key) ?? 0;
  }
}
interface Row {
  readonly name: string;
}
export function f(rows: Row[]): string[] {
  const names: string[] = [];
  for (const row of rows) {
    names.push(row.name);
  }
  return names;
}
export function g(): number {
  return new Table().get("a");
}
