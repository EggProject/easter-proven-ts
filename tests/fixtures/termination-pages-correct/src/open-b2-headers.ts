export function f(headers: Headers): string[] {
  const all: string[] = [];
  for (const [name, value] of headers) {
    all.push(name + value);
  }
  return all;
}
