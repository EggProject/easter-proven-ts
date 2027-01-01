// A write at an index that a condition does not put below the length makes the list longer.

export function nextElement(values: number[]): void {
  for (let index: number = 0; index < values.length; index += 1) {
    values[index + 1] = 0;
  }
}

export function movedByFunction(values: number[]): void {
  let index: number = 0;
  const bump: () => void = (): void => {
    index += 2;
  };
  while (index < values.length) {
    bump();
    values[index] = 1;
    index -= 1;
  }
}

export function fromFraction(values: number[]): void {
  for (let index: number = -0.5; index < values.length - 0.5; index += 1) {
    values[index + 0.5] = 0;
  }
}

export function otherWay(values: number[]): void {
  for (let index: number = 0; index < values.length; index += 1) {
    if (index + 1 >= values.length) {
      values[index + 1] = 0;
    }
  }
}

export function afterCondition(values: number[]): void {
  let next: number = 0;
  for (let index: number = 0; index < values.length; index += 1) {
    if (next < values.length) {
      next += 1;
      values[next] = 0;
    }
  }
}
