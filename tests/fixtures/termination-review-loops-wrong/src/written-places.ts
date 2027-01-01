interface Box {
  lines: number[];
}

// One field has several spellings, and each of these rounds gives it a longer list.
export function byText(box: Box): void {
  let index: number = 0;
  while (index < box.lines.length) {
    box["lines"] = [...box.lines, 1];
    index += 1;
  }
}

export function byName(box: Box): void {
  let index: number = 0;
  while (index < box["lines"].length) {
    box.lines = [...box.lines, 1];
    index += 1;
  }
}

export function byCalculatedName(box: Box, name: "lines"): void {
  let index: number = 0;
  while (index < box.lines.length) {
    box[name] = [...box.lines, 1];
    index += 1;
  }
}

// The field with the name length belongs to an object, not to a list.
export function fieldNamedLength(box: { length: number[] }): void {
  let index: number = 0;
  while (index < box.length.length) {
    box.length = [...box.length, 1];
    index += 1;
  }
}

// The types say that a number is written.
export function behindAssertion(box: Box): void {
  let index: number = 0;
  while (index < box.lines.length) {
    (box as unknown as { lines: number }).lines = [...box.lines, 1] as unknown as number;
    index += 1;
  }
}

export function behindPattern(box: Box): void {
  let index: number = 0;
  while (index < box.lines.length) {
    [(box as unknown as { lines: number }).lines] = [[...box.lines, 1]] as unknown as number[];
    index += 1;
  }
}

// The list loses its element under another name, and the write puts it back.
export function underTwoNames(): void {
  const values: number[] = [1];
  const other: number[] = values;
  const index: number = 0;
  while (index < values.length && other.length > 0) {
    other.pop();
    values[index] = 0;
  }
}

// The same text names another list in the inner block.
export function sameText(box: { readonly lines: number[] }, other: { readonly lines: number[] }): void {
  while (box.lines.length > 0) {
    const held: { readonly lines: number[] } = other;
    {
      const box: { readonly lines: number[] } = held;
      box.lines.pop();
    }
  }
}
