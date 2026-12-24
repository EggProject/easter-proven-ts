import type { NonEmptyString } from "@easter-proven-ts/types";

export function label(name: string): NonEmptyString {
  return name === "" ? "none" : name;
}
export function labelWrong(name: string): NonEmptyString {
  return name === "" ? name : "some";
}
