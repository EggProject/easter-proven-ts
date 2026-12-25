export function described(pattern: RegExp): string {
  return pattern instanceof RegExp ? "pattern" : "impossible";
}
