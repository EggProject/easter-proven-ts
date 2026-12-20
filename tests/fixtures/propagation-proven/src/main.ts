import type { NonNegative, Owned } from "@easter-proven-ts/types";

export function identity<Type>(value: Owned<Type>): Type {
  return value;
}

export function pick<Type>(first: Owned<Type>, second: Owned<Type>, takeFirst: boolean): Type {
  return takeFirst ? first : second;
}

export function half(value: NonNegative): NonNegative {
  return value / 2;
}

// let and const initialised from a tracked value.
export function throughLet(value: NonNegative): NonNegative {
  let copy = value;
  const again = copy;
  return again;
}

// A let reassigned with a tracked value keeps a tracked value.
export function reassignTracked(value: NonNegative, other: NonNegative, useOther: boolean): NonNegative {
  let result = value;
  if (useOther) {
    result = other;
  }
  return result;
}

// The declared return type of the callee is a fact about the result.
export function throughCall(value: NonNegative): NonNegative {
  const halved = half(value);
  return halved;
}

// A generic call returns one of its arguments of its generic type.
export function throughGeneric(value: NonNegative): NonNegative {
  const other = identity(value);
  return other;
}

export function throughGenericPick(value: NonNegative, other: NonNegative, first: boolean): NonNegative {
  return pick(value, other, first);
}

// Every element of an array literal is one of the listed values.
export function throughArray(value: NonNegative, other: NonNegative): NonNegative {
  const values = [value, other];
  return values[1];
}

export function throughForOf(value: NonNegative, other: NonNegative): NonNegative {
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
export function throughMap(value: NonNegative): NonNegative {
  const values = [value];
  const halves = values.map((element: NonNegative): NonNegative => half(element));
  return halves[0];
}

// Arguments are proven through the same facts.
export function argumentThroughArray(value: NonNegative): NonNegative {
  const values = [value];
  return half(values[0]);
}
