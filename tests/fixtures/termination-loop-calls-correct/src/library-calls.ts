// Functions of the library that change nothing they get: while they run, the list keeps its length.

export interface Item {
  readonly name: string;
  readonly count: number;
  readonly tags: readonly string[];
  readonly scores: Readonly<Record<string, number>>;
}

export function objects(items: readonly Item[]): string[] {
  const lines: string[] = [];
  for (const item of items) {
    for (const [name] of Object.entries(item.scores)) {
      lines.push(name);
    }
    lines.push(JSON.stringify(item), Object.assign({}, item).name, structuredClone(item).name);
  }
  return lines;
}

export function texts(items: readonly Item[]): string[] {
  const lines: string[] = [];
  for (const item of items) {
    if (/^a/u.test(item.name)) {
      lines.push(new Date(item.count).toISOString());
    }
    lines.push(item.name.replace(/a/gu, (found: string): string => found.toUpperCase()));
  }
  return lines;
}

export function errors(items: readonly Item[]): string[] {
  const lines: string[] = [];
  for (const item of items) {
    lines.push(new Error(item.name, { cause: item }).message);
    setTimeout((): void => {
      console.log(item.name);
    }, 0);
  }
  return lines;
}

export function byIndex(items: readonly Item[]): string[] {
  const lines: string[] = [];
  for (let index = 0; index < items.length; index++) {
    const item = items[index];
    if (item === undefined) {
      continue;
    }
    lines.push(JSON.stringify(item), String(new Set(item.tags).size));
  }
  return lines;
}

const item: Item = { name: "a", count: 0, tags: ["b"], scores: { c: 1 } };

export const probe = (): string =>
  [...objects([item]), ...texts([item]), ...errors([item]), ...byIndex([item])].join("|");
