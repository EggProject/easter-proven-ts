import type { PositiveInteger, PositiveOrZeroInteger } from "@easter-proven-ts/types";

function* zeros(): Generator<number, void> {
  for (;;) {
    yield 0;
  }
}

function* naturals(): Generator<number, void> {
  let next = 0;
  for (;;) {
    yield next;
    next = next + 1;
  }
}

// The generators never end, and each reader counts its rounds up to a limit.
export function countsElements(): number {
  let seen = 0;
  for (const value of zeros()) {
    seen += 1;
    if (seen >= 20) {
      return value + seen;
    }
  }

  return seen;
}

export function sumOfOdd(limit: PositiveInteger): number {
  let sum = 0;
  let count = 0;
  for (const value of naturals()) {
    if (count >= limit) {
      break;
    }
    count += 1;
    if (value % 2 === 0) {
      continue;
    }
    sum += value;
  }

  return sum;
}

export function errorAfterThree(): void {
  let left = 3;
  for (const value of zeros()) {
    if (left <= 0) {
      throw new Error(`three elements before ${value}`);
    }
    left -= 1;
  }
}

export function firstTwo(): number {
  const [first, second] = zeros();

  return (first ?? 1) + (second ?? 1);
}

// A generator that counts can be read to its end, whatever gives its elements.
function* take(count: PositiveInteger, from: Iterable<number>): Generator<number, void> {
  let seen = 0;
  for (const value of from) {
    if (seen >= count) {
      return;
    }
    seen += 1;
    yield value;
  }
}

export function firstNaturals(count: PositiveInteger): number[] {
  return [...take(count, naturals())];
}

// Every element that the loop adds is read too, and the loop stops after ten.
export function growsToLimit(): number {
  const all: Set<number> = new Set([1]);
  let rounds = 0;
  for (const value of all) {
    if (rounds >= 10) {
      break;
    }
    rounds += 1;
    all.add(value + 1);
  }

  return all.size;
}

export function listGrowsToLimit(): number {
  const list: number[] = [1];
  let rounds = 0;
  for (const value of list) {
    if (rounds >= 10) {
      break;
    }
    rounds += 1;
    list.push(value);
  }

  return list.length;
}

function* countTo(count: PositiveOrZeroInteger): Generator<number, void> {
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
