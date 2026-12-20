import type { NonNegative } from "@ts-contracts/types";

export function id<T>(value: T): T {
  return value;
}

export function pick<T>(first: T, second: T, takeFirst: boolean): T {
  return takeFirst ? first : second;
}

export function half(value: NonNegative): NonNegative {
  return value / 2;
}

// let and const initialised from a tracked value.
export function throughLet(x: NonNegative): NonNegative {
  let copy = x;
  const again = copy;
  return again;
}

// A let reassigned with a tracked value keeps a tracked value.
export function reassignTracked(x: NonNegative, y: NonNegative, useY: boolean): NonNegative {
  let result = x;
  if (useY) {
    result = y;
  }
  return result;
}

// The declared return type of the callee is a fact about the result.
export function throughCall(x: NonNegative): NonNegative {
  const h = half(x);
  return h;
}

// A generic call returns one of its arguments of type T.
export function throughGeneric(x: NonNegative): NonNegative {
  const y = id(x);
  return y;
}

export function throughGenericPick(x: NonNegative, y: NonNegative, first: boolean): NonNegative {
  return pick(x, y, first);
}

// Every element of an array literal is one of the listed values.
export function throughArray(x: NonNegative, y: NonNegative): NonNegative {
  const xs = [x, y];
  return xs[1];
}

export function throughForOf(x: NonNegative, y: NonNegative): NonNegative {
  const xs = [x, y];
  for (const v of xs) {
    if (v > 10) {
      return v;
    }
  }
  return 0;
}

// Elements of map's result carry the return contract of the callback; the
// callback's parameter contract is proven for every element.
export function throughMap(x: NonNegative): NonNegative {
  const xs = [x];
  const halves = xs.map((v: NonNegative): NonNegative => half(v));
  return halves[0];
}

// Arguments are proven through the same facts.
export function argumentThroughArray(x: NonNegative): NonNegative {
  const xs = [x];
  return half(xs[0]);
}
