// ArrayLike says that a value has a length and elements, and nothing about an iterator. Array.from takes the iterator when there is one, and reads the length once when there is none. Only an object of another program can have an iterator without an end here, and the emitted code counts its elements.
export function list(values: ArrayLike<number>): number[] {
  return Array.from(values);
}

export function mapped(values: ArrayLike<number>, steps: string[]): number[] {
  return Array.from(values, (value: number, index: number): number => {
    steps.push(`${index}`);
    return value * 2;
  });
}

export function either(values: ArrayLike<number> | readonly number[] | undefined): number[] {
  return Array.from(values ?? []);
}

export function bytes(values: ArrayLike<number>): number {
  return Uint8Array.from(values).length;
}

export function bytesOfList(values: readonly number[]): number {
  return Uint8Array.from(values).length;
}
