// Reflect.apply and Reflect.construct that can go on without an end, and functions that
// come from outside.
class Item {
  public readonly price: number;
  public constructor(price: number) {
    this.price = price;
  }
}
class Other extends Item {}
class Endless {
  public constructor() {
    Reflect.construct(Endless, []);
  }
}
function kept(price: number): number {
  return price;
}
export function outside(run: (value: number) => number): number {
  return Reflect.apply(run, undefined, [1]);
}
export function choice(flag: boolean, run: () => number): number {
  return Reflect.apply(flag ? (): number => 1 : run, undefined, []);
}
export function newTarget(): Item {
  return Reflect.construct(Item, [1], Other);
}
export function construct(): void {
  Reflect.construct(Endless, []);
}
export function rising(value: number): number {
  return value > 0 ? Reflect.apply(rising, undefined, [value + 1]) : 0;
}
export function element(): number {
  return Reflect.apply(kept, undefined, [element()]);
}
export function callback(): number {
  return Reflect.apply((run: () => number): number => run(), undefined, [callback]);
}
export function receiver(): number {
  return Reflect.apply(
    function (this: { run: () => number }): number {
      return this.run();
    },
    { run: receiver },
    [],
  );
}
export function bound(): number {
  return Reflect.apply(bound.bind(undefined), undefined, []);
}
export function nested(): number {
  return Reflect.apply(Reflect.apply, undefined, [nested, undefined, []]) as number;
}
export function endless(): number {
  return Reflect.apply(
    (): number => {
      for (;;) {}
    },
    undefined,
    [],
  );
}
export function spread(): number {
  const own = {
    *[Symbol.iterator](): Generator<number, void> {
      while (true) {
        yield 1;
      }
    },
  };
  return Reflect.apply(kept, undefined, [...own]);
}
export function shadow(): number {
  const Reflect = {
    apply(run: () => number, self: undefined, list: readonly number[]): number {
      return shadow();
    },
  };
  return Reflect.apply(shadow, undefined, []);
}
