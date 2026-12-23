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
