import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Type> {
  value: Type;
  set(value: Type): void;
}

export function filled(first: Box<number>, second: Box<PositiveOrZeroNumber>): void {
  let box = first;
  box = second;
  box.set(1);
}

export function filledWrong(first: Box<number>, second: Box<PositiveOrZeroNumber>): void {
  let box = first;
  box = second;
  box.set(-1);
}

export function filledPlain(first: Box<number>, second: Box<number>): void {
  let box = first;
  box = second;
  box.set(-1);
}
