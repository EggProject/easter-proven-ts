// A list from outside, whose indexOf is searched.
export function f(values: { indexOf(value: string, start?: number): number }): number {
  let count = 0;
  let position = values.indexOf(" ");
  while (position !== -1) {
    count = 1;
    position = values.indexOf(" ", position + 1);
  }
  return count;
}
