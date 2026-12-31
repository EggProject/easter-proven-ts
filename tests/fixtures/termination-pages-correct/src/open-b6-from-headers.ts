export function f(headers: Headers): Record<string, string> {
  return Object.fromEntries(headers);
}
