// A tree that is built from its rows, and lists that a text gives.
interface Row {
  readonly id: string;
  readonly parent: string;
}

interface Branch {
  readonly id: string;
  readonly children: Branch[];
}

export function treeOf(rows: readonly Row[]): number {
  const branches: Map<string, Branch> = new Map();
  const roots: Branch[] = [];
  for (const row of rows) {
    branches.set(row.id, { id: row.id, children: [] });
  }
  for (const row of rows) {
    const branch = branches.get(row.id);
    const parent = branches.get(row.parent);
    if (branch !== undefined) {
      if (parent === undefined) {
        roots.push(branch);
      } else {
        parent.children.push(branch);
      }
    }
  }
  return roots.length;
}

export function addToParsed(text: string): number {
  const baskets = JSON.parse(text) as { readonly prices: string[] }[];
  for (const basket of baskets) {
    basket.prices.push("1");
  }
  return baskets.length;
}

// What a generator gets from the code that reads it.
export function* waiting(): Generator<number, void, string> {
  const got = yield 1;
  if (got.length > 1) {
    yield 2;
  }
}

export function start(): void {
  const steps = waiting();
  steps.next();
  steps.next("a");
}
