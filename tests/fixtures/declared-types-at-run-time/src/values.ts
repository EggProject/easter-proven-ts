export enum Access {
  None = 0,
  Read = 1,
  Write = 2,
  Highest = 0x80000000,
}

export function isAllowed(access: Access): boolean {
  return access !== Access.None;
}

export function withoutWrite(access: Access): Access {
  return access & ~Access.Write;
}

export type Name = string & { readonly brand: "Name" };

export function textOf(name: Name): string {
  return name;
}

export function onServer(price: number): number {
  "use server";
  return price;
}

export const Shape = class {
  size: number = 1;
  isBiggerThan(other: this): boolean {
    return this.size > other.size;
  }
};

export enum Mixed {
  Name = "x",
  Low = -3,
  Size = "abc".length,
}

export function isNamed(value: Mixed): boolean {
  return value === Mixed.Name;
}

export enum Flag {
  Only = 4,
}

export function hasFlag(flag: Flag): boolean {
  return flag === Flag.Only;
}
