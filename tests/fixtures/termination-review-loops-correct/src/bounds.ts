// The conditions in front of a write put its index below the length, so the list gets no longer.

export function clearedPairs(values: number[]): void {
  for (let index: number = 0; index + 1 < values.length; index += 1) {
    values[index + 1] = 0;
  }
}

export function leaving(values: number[]): void {
  for (let index: number = 0; index < values.length; index += 1) {
    const next: number = index + 1;
    if (next >= values.length) {
      return;
    }
    values[next] = 0;
  }
}

export function insertion(values: number[]): void {
  for (let index: number = 1; index < values.length; index += 1) {
    let place: number = index;
    while (place > 0 && place < values.length) {
      values[place - 1] = values[place] ?? 0;
      place -= 1;
    }
  }
}

export function sorted(values: number[]): void {
  for (let round: number = 0; round < values.length; round += 1) {
    for (let index: number = 0; index < values.length - round - 1; index += 1) {
      const one: number = values[index] ?? 0;
      const two: number = values[index + 1] ?? 0;
      if (one > two) {
        values[index] = two;
        values[index + 1] = one;
      }
    }
  }
}
