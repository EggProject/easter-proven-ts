// Each reader counts its rounds, and something takes the count back or moves the limit.
function* zeros(): Generator<number, void> {
  for (;;) {
    yield 0;
  }
}

let shared = 0;

function* resetsShared(): Generator<number, void> {
  for (;;) {
    shared = 0;
    yield 1;
  }
}

export function countOfModule(): number {
  shared = 0;
  for (const value of resetsShared()) {
    shared += 1;
    if (shared > 5) {
      return value;
    }
  }

  return 0;
}

export function countInStep(): number {
  let seen = 0;
  function* resets(): Generator<number, void> {
    for (;;) {
      seen = 0;
      yield 1;
    }
  }
  for (const value of resets()) {
    seen += 1;
    if (seen > 5) {
      return value;
    }
  }

  return 0;
}

export function countInStoredGenerator(): number {
  let seen = 0;
  function* resets(): Generator<number, void> {
    for (;;) {
      seen = 0;
      yield 1;
    }
  }
  const made = resets();
  for (const value of made) {
    seen += 1;
    if (seen > 5) {
      return value;
    }
  }

  return 0;
}

export function countInIterator(): number {
  let seen = 0;
  const source = {
    [Symbol.iterator](): Iterator<number> {
      return {
        next(): IteratorResult<number> {
          seen = 0;

          return { done: false, value: 1 };
        },
      };
    },
  };
  for (const value of source) {
    seen += 1;
    if (seen > 5) {
      return value;
    }
  }

  return 0;
}

export function limitMoves(): number {
  let seen = 0;
  let limit = 5;
  function* raises(): Generator<number, void> {
    for (;;) {
      limit += 1;
      yield 1;
    }
  }
  for (const value of raises()) {
    seen += 1;
    if (seen > limit) {
      return value;
    }
  }

  return 0;
}

export function limitIsSize(): number {
  const all: Set<number> = new Set([1]);
  let rounds = 0;
  for (const value of all) {
    all.add(value + 1);
    rounds += 1;
    if (rounds > all.size) {
      break;
    }
  }

  return all.size;
}

export function finallyGoesOn(): number {
  let seen = 0;
  for (const value of zeros()) {
    try {
      seen += 1 + value;
      if (seen > 5) {
        break;
      }
    } finally {
      seen = 0;
      continue;
    }
  }

  return seen;
}

export function limitIsInfinite(): number {
  let seen = 0;
  for (const value of zeros()) {
    seen += 1;
    if (seen > 1e999) {
      return value;
    }
  }

  return seen;
}

let given = 0;

function* takesFive(): Generator<number, void> {
  for (const value of zeros()) {
    if (given >= 5) {
      return;
    }
    given += 1;
    yield value;
  }
}

export function readerTakesBack(): number {
  let sum = 0;
  given = 0;
  for (const value of takesFive()) {
    given = 0;
    sum += value;
  }

  return sum;
}
