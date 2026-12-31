import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

function* loweringSteps(value: { price: number }): Generator<number, void, void> {
  yield 1;
  value.price = -1;
  yield 2;
}
function* loweringAtTheEnd(value: { price: number }): Generator<number, void, void> {
  try {
    yield 1;
  } finally {
    value.price = -1;
  }
}
function* plainSteps(value: { price: number }): Generator<number, void, void> {
  yield value.price;
  yield 2;
}

export function steppedWrong(item: Item): PositiveOrZeroNumber {
  for (const step of loweringSteps(item)) {
    if (step > 1) {
      break;
    }
  }
  return item.price;
}
export function leftEarlyWrong(price: PositiveOrZeroNumber): Item {
  const item: Item = { price };
  for (const step of loweringAtTheEnd(item)) {
    if (step > 0) {
      return item;
    }
  }
  return { price: 0 };
}
export function takenApartWrong(item: Item): PositiveOrZeroNumber {
  const [first] = loweringAtTheEnd(item);
  return first === 1 ? item.price : 0;
}
export function stepped(item: Item): PositiveOrZeroNumber {
  for (const step of plainSteps(item)) {
    if (step > 1) {
      break;
    }
  }
  return item.price;
}
