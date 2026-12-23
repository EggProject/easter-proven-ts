import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

export function identity<Type>(value: Owned<Type>): Type {
  return value;
}

export function pick<Type>(first: Owned<Type>, second: Owned<Type>, takeFirst: boolean): Type {
  return takeFirst ? first : second;
}

export function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value / 2;
}

// let and const initialised from a tracked value.
export function throughLet(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let copy = value;
  const again = copy;
  return again;
}

// A let reassigned with a tracked value keeps a tracked value.
export function reassignTracked(value: PositiveOrZeroNumber, other: PositiveOrZeroNumber, useOther: boolean): PositiveOrZeroNumber {
  let result = value;
  if (useOther) {
    result = other;
  }
  return result;
}

// The declared return type of the callee is a fact about the result.
export function throughCall(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const halved = half(value);
  return halved;
}

// A generic call returns one of its arguments of its generic type.
export function throughGeneric(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const other = identity(value);
  return other;
}

export function throughGenericPick(value: PositiveOrZeroNumber, other: PositiveOrZeroNumber, first: boolean): PositiveOrZeroNumber {
  return pick(value, other, first);
}

// Every element of an array literal is one of the listed values.
export function throughArray(value: PositiveOrZeroNumber, other: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value, other];
  return values[1];
}

export function throughForOf(value: PositiveOrZeroNumber, other: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value, other];
  for (const element of values) {
    if (element > 10) {
      return element;
    }
  }
  return 0;
}

// Elements of map's result carry the return contract of the callback; the
// callback's parameter contract is proven for every element.
export function throughMap(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value];
  const halves = values.map((element: PositiveOrZeroNumber): PositiveOrZeroNumber => half(element));
  return halves[0];
}

// Arguments are proven through the same facts.
export function argumentThroughArray(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value];
  return half(values[0]);
}
