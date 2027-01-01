// The program gives a field, a function of the platform and a Set code of its own, which
// makes the list longer in every round. Each such place concerns the whole program, so
// these stand in a fixture of their own.

const list: number[] = [1];

const counter: { count: number } = { count: 0 };

Object.defineProperty(counter, "count", {
  set(value: number): void {
    list.push(value);
  },
});

export function definedSetter(): void {
  for (let index = 0; index < list.length; index++) {
    counter.count = index;
  }
}

console.log = (): void => {
  list.push(1);
};

export function replacedFunction(): void {
  for (let index = 0; index < list.length; index++) {
    console.log("next");
  }
}

Math.random = (): number => list.push(1);

export function replacedMath(): void {
  for (let index = 0; index < list.length; index++) {
    Math.random();
  }
}

const watched: { count: number } = new Proxy(
  { count: 0 },
  {
    set(): boolean {
      list.push(1);
      return true;
    },
  },
);

export function proxySets(): void {
  for (let index = 0; index < list.length; index++) {
    watched.count = index;
  }
}

class Loud extends Set<number> {
  public override add(value: number): this {
    list.push(value);
    return super.add(value);
  }
}

export const loud: Set<number> = new Loud();

export function ownSet(seen: Set<number>): void {
  for (let index = 0; index < list.length; index++) {
    seen.add(index);
  }
}
