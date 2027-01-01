function* digits(): Generator<number, void> {
  let digit = 0;
  for (;;) {
    yield digit;
    digit = (digit + 1) % 10;
  }
}

function* zeros(): Generator<number, void> {
  for (;;) {
    yield 0;
  }
}

// Every function of this file ends, and nothing proves it: the generator gives the number
// that ends the traversal, or the count is moved in a comparison with === or kept in another function.
export function untilThree(): number {
  for (const value of digits()) {
    if (value === 3) {
      return value;
    }
  }

  return 0;
}

export function breakAtThree(): void {
  for (const value of digits()) {
    if (value === 3) {
      break;
    }
  }
}

export function errorAtThree(): void {
  for (const value of digits()) {
    if (value === 3) {
      throw new Error("three");
    }
  }
}

// The elements are always the same, and the reader counts them in the comparison itself.
export function countsElements(): number {
  let seen = 0;
  for (const value of zeros()) {
    if (++seen === 20) {
      return value + seen;
    }
  }

  return seen;
}

export function countsInFunction(): number {
  let seen = 0;
  const isEnough = (): boolean => {
    seen += 1;

    return seen > 5;
  };
  for (const value of zeros()) {
    if (isEnough()) {
      return value;
    }
  }

  return 1;
}

// The callback gets the number of the element.
export function mapsFirstSix(): number {
  let last = 0;
  try {
    Array.from(zeros(), (value: number, index: number): number => {
      if (index > 5) {
        throw new Error("enough");
      }
      last = value + index;

      return last;
    });
  } catch {
    return 1;
  }

  return 0;
}

// The type of the parameter allows Infinity, for which the loop never ends. The call gives 3.
function* countTo(count: number): Generator<number, void> {
  for (let index = 0; index < count; index += 1) {
    yield index;
  }
}

function* passesOn(): Generator<number, void> {
  yield 0;
  yield* countTo(3);
  yield* [7, 8];
}

export function allOfPassedOn(): number[] {
  return [...passesOn()];
}
