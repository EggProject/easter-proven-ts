// The code that adds the element does not name the collection that is read: each traversal never ends.
interface Named {
  readonly name: string;
}

export function readsNames(items: ReadonlySet<Named>): string {
  let text = "";
  for (const item of items) {
    text = item.name;
  }

  return text;
}

export function getterAdds(): string {
  const all: Set<Named> = new Set();
  const make = (): Named => ({
    get name(): string {
      all.add(make());

      return "a";
    },
  });
  all.add(make());

  return readsNames(all);
}

interface Hooks {
  readonly visit: (value: number) => void;
}

export function callsHook(values: ReadonlyMap<number, number>, hooks: Hooks): number {
  for (const [key] of values) {
    hooks.visit(key);
  }

  return values.size;
}

export function hookAdds(): number {
  const all: Map<number, number> = new Map([[1, 1]]);

  return callsHook(all, {
    visit: (key: number): void => {
      all.set(key + 1, 1);
    },
  });
}

export function addsToField(values: Set<number>): number {
  const holder = { same: values };
  for (const value of values) {
    holder.same.add(value + 1);
  }

  return values.size;
}

export function addsToSecond(values: ReadonlySet<string>, same: Set<string>): number {
  for (const value of values) {
    same.add(`${value}a`);
  }

  return values.size;
}

export function hidesArguments(): number {
  const all: Set<string> = new Set(["a"]);

  return addsToSecond.call(undefined, all, all);
}

export function addsToThird(values: ReadonlySet<bigint>, same: Set<bigint>): number {
  for (const value of values) {
    same.add(value + 1n);
  }

  return values.size;
}

export function spreadsArguments(): number {
  const all: Set<bigint> = new Set([1n]);
  const both: [Set<bigint>, Set<bigint>] = [all, all];

  return addsToThird(...both);
}
