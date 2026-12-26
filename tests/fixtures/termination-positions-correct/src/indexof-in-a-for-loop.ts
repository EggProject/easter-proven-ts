// IndexOf in a for loop.
export function f(text: string): number {
  const separator = ", ";
  let count = 0;
  for (
    let at = text.indexOf(separator);
    at >= 0;
    at = text.indexOf(separator, at + separator.length)
  ) {
    count = at;
  }
  return count;
}
