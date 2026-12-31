import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// What runs before the body of a function reads only checked parameters: super(...), a default value
// and a computed key. Each function writes its price into the registry there.
interface Registry {
  last: PositiveOrZeroNumber;
  count: number;
}

class Base {
  readonly amount: number;
  constructor(amount: number) {
    this.amount = amount;
  }
}

export class Priced extends Base {
  constructor(price: PositiveOrZeroNumber, registry: Registry) {
    super((registry.last = price));
  }
}

export class PricedWithFields extends Base {
  readonly note: string = "tea";
  constructor(
    readonly price: PositiveOrZeroNumber,
    registry: Registry,
  ) {
    super((registry.last = price));
  }
}

export class PricedWithDirective extends Base {
  constructor(price: PositiveOrZeroNumber, registry: Registry) {
    "use server";
    super((registry.last = price));
  }
}

export function defaulted(
  price: PositiveOrZeroNumber,
  registry: Registry,
  kept: number = (registry.last = price),
): number {
  return kept;
}

export class Kept {
  readonly kept: number;
  constructor(price: PositiveOrZeroNumber, registry: Registry, kept: number = (registry.last = price)) {
    this.kept = kept;
  }
}

export const arrow = (
  price: PositiveOrZeroNumber,
  registry: Registry,
  kept: number = (registry.last = price),
): number => kept;

export async function later(
  price: PositiveOrZeroNumber,
  registry: Registry,
  kept: number = (registry.last = price),
): Promise<number> {
  return kept;
}

export function inPattern(
  price: PositiveOrZeroNumber,
  registry: Registry,
  { kept = (registry.last = price) }: { readonly kept?: number },
): number {
  return kept;
}

export function besideInPattern(
  registry: Registry,
  { price, kept = (registry.last = price) }: { readonly price: PositiveOrZeroNumber; readonly kept?: number },
): number {
  return kept;
}

export function nested(
  registry: Registry,
  {
    price,
    inner: { kept } = { kept: (registry.last = price) },
  }: { readonly price: PositiveOrZeroNumber; readonly inner?: { readonly kept: number } },
): number {
  return kept;
}

export function wholePattern(
  price: PositiveOrZeroNumber,
  registry: Registry,
  { kept }: { readonly kept: number } = { kept: (registry.last = price) },
): number {
  return kept;
}

function counted(registry: Registry): PositiveInteger {
  registry.count = registry.count + 1;
  return 1;
}

// The default value does not read the price, and still it does not run after a wrong one.
export function unrelated(
  price: PositiveOrZeroNumber,
  registry: Registry,
  count: PositiveInteger = counted(registry),
): number {
  return price + count;
}

// The check of a default value stands behind it, and before the next one.
export function chained(
  registry: Registry,
  first: PositiveOrZeroNumber = 2,
  second: number = (registry.last = first),
): number {
  return second;
}

export function optionalBefore(
  registry: Registry,
  price?: PositiveOrZeroNumber,
  kept: number = (registry.last = price === undefined ? 3 : price),
): number {
  return kept;
}

function keyFor(registry: Registry): "kept" {
  registry.count = registry.count + 1;
  return "kept";
}

export function computedKey(
  price: PositiveOrZeroNumber,
  registry: Registry,
  { [keyFor(registry)]: kept }: { readonly kept: number },
): number {
  return kept;
}

// A class without a name has the name of its parameter.
interface Named {
  readonly name: string;
}
export function withClass(
  registry: Registry,
  kind: Named = class {
    static readonly made: PositiveInteger = counted({ last: 0, count: 0 });
  },
): string {
  return `${kind.name}, count ${registry.count}`;
}
