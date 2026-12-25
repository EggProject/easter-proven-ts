import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function present(
  prices: ReadonlyMap<string, number>,
  names: readonly string[],
): PositiveOrZeroNumber {
  let last: number = 1;
  for (const name of names) {
    const found = prices.get(name);
    if (found !== undefined) {
      last = found;
    }
  }
  return last === undefined ? -1 : 1;
}
export function presentText(
  names: readonly string[],
  change: (name: string) => string,
): PositiveOrZeroNumber {
  let last: string = "a";
  for (const name of names) {
    last = change(name);
  }
  return last === undefined ? -1 : 1;
}
export function absentWrong(
  prices: ReadonlyMap<string, number>,
  names: readonly string[],
): PositiveOrZeroNumber {
  let last: number | undefined = 1;
  for (const name of names) {
    last = prices.get(name);
  }
  return last === undefined ? -1 : 1;
}
export function absentTextWrong(
  prices: ReadonlyMap<string, string>,
  names: readonly string[],
): PositiveOrZeroNumber {
  let last: string | undefined = "a";
  for (const name of names) {
    last = prices.get(name);
  }
  return last === undefined ? -1 : 1;
}
export function absentInCallbackWrong(
  prices: ReadonlyMap<string, number>,
  names: readonly string[],
): PositiveOrZeroNumber {
  let last: number | undefined = 1;
  names.forEach((name: string): void => {
    last = prices.get(name);
  });
  return last === undefined ? -1 : 1;
}
export function absentFoldWrong(
  prices: ReadonlyMap<string, number>,
  names: readonly string[],
): PositiveOrZeroNumber {
  const last = names.reduce(
    (_previous: number | undefined, name: string): number | undefined =>
      prices.get(name),
    1,
  );
  return last === undefined ? -1 : 1;
}
