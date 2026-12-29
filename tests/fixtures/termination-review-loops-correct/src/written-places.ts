interface Box {
  lines: number[];
}

export function otherField(box: Box): number {
  const result: { more?: number[] } = {};
  let index: number = 0;
  while (index < box.lines.length) {
    result["more"] = [1];
    index += 1;
  }
  return result.more === undefined ? 0 : 1;
}

export function numbersBeside(box: Box, marks: number[]): void {
  for (let index: number = 0; index < box["lines"].length; index += 1) {
    marks[0] = index;
  }
}

export function countingField(box: { readonly lines: number[]; count: number }): void {
  for (let index: number = 0; index < box.lines.length; index += 1) {
    box.count = 1;
  }
}

export function ownGroups(box: Box): number {
  const groups: Record<string, number[]> = {};
  for (let index: number = 0; index < box.lines.length; index += 1) {
    groups[String(index)] = [index];
  }
  return Object.keys(groups).length === 0 ? 0 : 1;
}

export function shorterField(box: Box): void {
  while (box.lines.length > 0) {
    box.lines.length = box.lines.length - 1;
  }
}

export function takenFromField(box: Box): void {
  while (box.lines.length > 0) {
    box["lines"].pop();
  }
}
