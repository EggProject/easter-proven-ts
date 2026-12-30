import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Value> {
  value: Value;
}

export function inAnArray(box: Box<number>): void {
  const boxes = [box];
  for (const one of boxes) {
    one.value = -1;
  }
}

export function inAnArrayWrong(box: Box<PositiveOrZeroNumber>): void {
  const boxes = [box];
  for (const one of boxes) {
    one.value = -1;
  }
}

export function inAnObject(box: Box<number>): void {
  const made = { box };
  made.box.value = -1;
}

export function inAnObjectWrong(box: Box<PositiveOrZeroNumber>): void {
  const made = { box };
  made.box.value = -1;
}

export function fromTheLibrary(box: Box<number>): void {
  const copy = structuredClone(box);
  copy.value = -1;
}

export function fromTheLibraryWrong(box: Box<PositiveOrZeroNumber>): void {
  const copy = structuredClone(box);
  copy.value = -1;
}

export function replaced(boxes: Box<number>[], box: Box<number>): void {
  const others = boxes.with(0, box);
  for (const one of others) {
    one.value = -1;
  }
}

export function replacedWrong(boxes: Box<number>[], box: Box<PositiveOrZeroNumber>): void {
  const others = boxes.with(0, box);
  for (const one of others) {
    one.value = -1;
  }
}
