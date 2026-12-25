import type { PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

type Item = { price: number };

export function changed(): readonly number[] {
  const item: Item = { price: 1 };
  const kept: number[] = [1, 2, 3, 4, 5, 6, 7, 8];
  [0].map((step: number): number => {
    item.price -= 1;
    kept.pop();
    return step;
  });
  [0].filter((step: number): boolean => {
    item.price -= 1;
    kept.pop();
    return step === 0;
  });
  [0].flatMap((step: number): number[] => {
    item.price -= 1;
    kept.pop();
    return [step];
  });
  [0].every((step: number): boolean => {
    item.price -= 1;
    kept.pop();
    return step === 0;
  });
  [0].some((step: number): boolean => {
    item.price -= 1;
    kept.pop();
    return step === 0;
  });
  [0].find((step: number): boolean => {
    item.price -= 1;
    kept.pop();
    return step === 0;
  });
  [0].reduce((steps: readonly number[], step: number): readonly number[] => {
    item.price -= 1;
    kept.pop();
    return [step];
  }, []);
  [0].reduceRight((steps: readonly number[], step: number): readonly number[] => {
    item.price -= 1;
    kept.pop();
    return [step];
  }, []);
  const price: PositiveOrZeroNumber = item.price;
  const count: PositiveInteger = kept.length;
  return [price, count];
}

export function unchanged(names: readonly string[]): readonly number[] {
  const item: Item = { price: 1 };
  const kept: number[] = [1, 2];
  names.map((name: string): string => name.trim());
  names.filter((name: string): boolean => name.includes("a"));
  names.every((name: string): boolean => {
    const short = name.slice(0, 1);
    return short === name;
  });
  const price: PositiveOrZeroNumber = item.price;
  const count: PositiveInteger = kept.length;
  return [price, count];
}

function lower(item: Item): number {
  item.price = -1;
  return item.price;
}
function lowerIn(parts: readonly string[], item: Item): number {
  item.price = -1;
  return parts.length;
}

export function changedByACall(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].map((step: number): number => {
    lower(item);
    return step;
  });
  return item.price;
}

export function changedByATemplate(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].map((step: number): number => {
    lowerIn`${item}`;
    return step;
  });
  return item.price;
}

export function changedByANamedCallback(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  [0].map((step: number): number => {
    [item].map(lower);
    return step;
  });
  return item.price;
}
