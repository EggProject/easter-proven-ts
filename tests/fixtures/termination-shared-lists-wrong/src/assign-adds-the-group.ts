// Object.assign puts the walked list into the record.
interface Entry {
  readonly key: string;
}
const groups: Record<string, Entry[]> = {};
export function group(list: Entry[]): void {
  for (const entry of list) {
    (groups[entry.key] ??= []).push(entry);
  }
}
export function run(): void {
  const list: Entry[] = [{ key: "a" }];
  Object.assign(groups, { a: list });
  group(list);
}
