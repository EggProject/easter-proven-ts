import type { NonEmptyString } from "@easter-proven-ts/types";

export function initial(name: NonEmptyString): NonEmptyString {
  return name.slice(0, 1);
}

export function lastCharacter(name: NonEmptyString): NonEmptyString {
  return name.slice(-1);
}

export function withoutFirst(name: string): NonEmptyString {
  return name.length > 1 ? name.slice(1) : "short";
}

export function initialWrong(name: string): NonEmptyString {
  return name.slice(0, 1);
}

export function withoutFirstWrong(name: NonEmptyString): NonEmptyString {
  return name.slice(1);
}

export function initialOfFirst(names: readonly NonEmptyString[]): NonEmptyString {
  const first = names[0];
  return first === undefined ? "none" : first.slice(0, 1);
}
