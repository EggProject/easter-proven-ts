// The length of a list or a text is a measure: `count` gets a list with one element less, and
// `reverse` a text with one code unit less.
export function count(values: readonly number[]): number {
  const [first, ...others] = values;
  return first === undefined ? 0 : 1 + count(others);
}
export function reverse(text: string): string {
  return text === "" ? "" : reverse(text.slice(1)) + text.slice(0, 1);
}
export function lettersWrong(text: string): number {
  return text === "" ? 0 : 1 + lettersWrong(text);
}
