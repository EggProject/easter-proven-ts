export function f(headers: Headers, other: Headers): void {
  for (const [name, value] of headers) {
    other.append(name, value);
  }
}
