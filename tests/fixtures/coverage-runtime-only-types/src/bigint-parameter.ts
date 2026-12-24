export function described(count: bigint): string {
  return typeof count === "bigint" ? "whole" : "impossible";
}
