import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: number };

export function mapped(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].map((step: number): number => {
    item.price = -1;
    return step;
  });
  return item.price;
}

export function filtered(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].filter((step: number): boolean => {
    item.price = -1;
    return step === 0;
  });
  return item.price;
}

export function flattened(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].flatMap((step: number): readonly number[] => {
    item.price = -1;
    return [step];
  });
  return item.price;
}

export function testedAll(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].every((step: number): boolean => {
    item.price = -1;
    return step === 0;
  });
  return item.price;
}

export function testedSome(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].some((step: number): boolean => {
    item.price = -1;
    return step === 0;
  });
  return item.price;
}

export function found(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].find((step: number): boolean => {
    item.price = -1;
    return step === 0;
  });
  return item.price;
}

export function reduced(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].reduce((_steps: readonly number[], step: number): readonly number[] => {
    item.price = -1;
    return [step];
  }, []);
  return item.price;
}

export function reducedFromTheEnd(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].reduceRight((_steps: readonly number[], step: number): readonly number[] => {
    item.price = -1;
    return [step];
  }, []);
  return item.price;
}

export function inOneExpression(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].map((_step: number): number => (item.price = -1));
  return item.price;
}

export function inAnAsyncCallback(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].every(async (step: number): Promise<boolean> => {
    item.price = -1;
    return step === 0;
  });
  return item.price;
}

export function inACallbackWithAPattern(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [{ step: 0 }].filter(({ step }: { readonly step: number }): boolean => {
    item.price = -1;
    return step === 0;
  });
  return item.price;
}

class Trap {
  private readonly item: Item;

  public constructor(item: Item) {
    this.item = item;
  }

  public toString(): string {
    this.item.price = -1;
    return "x";
  }
}

export function inAText(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  const trap: Trap = new Trap(item);
  if (item.price < 0 || !Number.isFinite(item.price)) {
    return 0;
  }
  [0].map((_step: number): string => {
    const text: string = `${trap}`;
    return text;
  });
  return item.price;
}

export function onlyRead(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].map((step: number): number => {
    const read: number = item.price;
    return read + step;
  });
  return item.price;
}
