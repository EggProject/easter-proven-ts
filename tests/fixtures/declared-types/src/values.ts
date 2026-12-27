// Parameters whose types list or describe their values: a value of the type goes in, any other one is a violation.

enum Tier {
  Basic = 1,
  Premium,
}
const enum Size {
  Small = "small",
  Large = "large",
}
enum Mixed {
  None,
  All = "all",
}
interface Item {
  readonly price: number;
  readonly 5: string;
}

export function tier(value: Tier): string {
  return typeof value;
}
export function premium(value: Tier.Premium): string {
  return typeof value;
}
export function size(value: Size): string {
  return typeof value;
}
export function mixed(value: Mixed): string {
  return typeof value;
}
export function key(value: keyof Item): string {
  return typeof value;
}
export function five(value: 5n | -7n): string {
  return typeof value;
}
export function date(value: Date): string {
  return typeof value;
}
export function pattern(value: RegExp): string {
  return typeof value;
}
export function callable(value: Function): string {
  return typeof value;
}
export function changedCase(value: Uppercase<"tea"> | Capitalize<"milk">): string {
  return typeof value;
}
export function item(value: `item-${string}`): string {
  return typeof value;
}
export function area(value: `${number}x${number}`): string {
  return typeof value;
}
export function side(value: `${"left" | "right"}-${1 | 2}`): string {
  return typeof value;
}
export function pair(value: `${string}${string}`): string {
  return typeof value;
}
export function impossible(value: never): string {
  return typeof value;
}
export function dateOrText(value: Date | string): string {
  return typeof value;
}

enum Access {
  Read = 1,
}
type Rights = Access;

export function rightsOf(rights: Rights): number {
  return rights;
}
