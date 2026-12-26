import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function conversionPushes(): PositiveOrZeroNumber {
  const values: number[] = [1];
  const text = {
    toString(): string {
      values.push(1);
      return "a";
    },
  };
  for (let index = 0; index < values.length; index++) {
    void `${text}`;
  }
  return 1;
}

export function comparisonPushes(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    [2, 1].sort((left: number, right: number): number => {
      values.push(1);
      return left - right;
    });
  }
  return 1;
}

export function assignWrites(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    Object.assign(values, { [String(values.length)]: 1 });
  }
  return 1;
}

export function patternWrites(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    [values[values.length]] = [1];
  }
  return 1;
}

export function forOfWrites(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    for (values[values.length] of [7]) {
    }
  }
  return 1;
}

export function lengthIsWritten(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    values.length = values.length + 1;
  }
  return 1;
}

export function entriesOfGrowing(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (const [index, value] of values.entries()) {
    values.push(index + value);
  }
  return 1;
}

export function ownLength(): PositiveOrZeroNumber {
  const values = {
    items: [1],
    get length(): number {
      return this.items.length;
    },
    append(): void {
      this.items.push(1);
    },
  };
  for (let index = 0; index < values.length; index++) {
    values.append();
  }
  return 1;
}
