// Each function keeps the way to add an element where the traversal does not see it.
const all = new Set<number>([1]);

const table: (() => void)[] = [];
table.push((): void => {
  all.add(all.size + 1);
});

const filled = new Array<() => void>(1).fill((): void => {
  all.add(all.size + 1);
});

[1, 2].forEach((step: number): void => {
  table.push((): void => {
    all.add(all.size + step);
  });
});

const adder = all.add.bind(all);
const tools = { add: all.add.bind(all) };

function runsPushed(from: ReadonlySet<number>): number {
  let last = 0;
  for (const value of from) {
    last = value;
    table[0]?.();
  }
  return last;
}

function runsFilled(from: ReadonlySet<number>): number {
  let last = 0;
  for (const value of from) {
    last = value;
    filled[0]?.();
  }
  return last;
}

function runsBound(from: ReadonlySet<number>): number {
  let last = 0;
  for (const value of from) {
    last = value;
    adder(last + 1);
  }
  return last;
}

function runsBoundInObject(from: ReadonlySet<number>): number {
  let last = 0;
  for (const value of from) {
    last = value;
    tools.add(last + 1);
  }
  return last;
}

export function runsAll(): number {
  return runsPushed(all) + runsFilled(all) + runsBound(all) + runsBoundInObject(all);
}

// Who gives the function can also hold the Set.
export function runsGiven(from: ReadonlySet<number>, visit: (value: number) => void): void {
  for (const value of from) {
    visit(value);
  }
}
