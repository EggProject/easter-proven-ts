// Each element of a list goes into the group of its key: in a record, in a Map, and in a
// Map of a field.
interface Entry {
  readonly key: string;
}

const groups: Record<string, Entry[]> = {};

export function groupInModule(list: readonly Entry[]): void {
  for (const entry of list) {
    (groups[entry.key] ??= []).push(entry);
  }
}

export function groupInRecord(list: readonly Entry[]): Record<string, Entry[]> {
  const found: Record<string, Entry[]> = {};
  for (const entry of list) {
    (found[entry.key] ??= []).push(entry);
  }
  return found;
}

export function groupInParameter(
  list: readonly Entry[],
  lists: Map<string, Entry[]>,
): void {
  for (const entry of list) {
    lists.get(entry.key)?.push(entry);
  }
}

export class Ledger {
  private readonly lists: Map<string, Entry[]> = new Map();

  public addAll(list: readonly Entry[]): void {
    for (const entry of list) {
      const group = this.lists.get(entry.key) ?? [];
      group.push(entry);
      this.lists.set(entry.key, group);
    }
  }
}

export function groupFromEntries(list: readonly Entry[]): Entry[][] {
  const lists: Map<string, Entry[]> = new Map([
    ["a", []],
    ["b", []],
  ]);
  for (const entry of list) {
    lists.get(entry.key)?.push(entry);
  }
  return [...lists.values()];
}
