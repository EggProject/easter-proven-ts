function* digits(): Generator<number, void> {
  let digit = 0;
  for (;;) {
    yield digit;
    digit = (digit + 1) % 10;
  }
}

// No digit is 11, so the generator starts again and again.
export function untilEleven(): number {
  for (const value of digits()) {
    if (value === 11) {
      return value;
    }
  }

  return 0;
}

export function breakAtEleven(): void {
  for (const value of digits()) {
    if (value === 11) {
      break;
    }
  }
}

export function spread(): number[] {
  return [...digits()];
}

export function rest(): number[] {
  const [, ...others] = digits();

  return others;
}

// The limit is not known, and no digit reaches 10.
export function untilLimit(limit: number): void {
  for (const value of digits()) {
    if (value === limit) {
      return;
    }
  }
}

// The state has two rounds: 1 and -1.
export function changesSign(): number {
  let sign = 1;
  for (const value of digits()) {
    sign = -sign;
    if (value === 0 && sign === 1) {
      return value;
    }
  }

  return sign;
}
