interface Box<Value> {
  value: Value;
}

export function inAnArray(box: Box<number>): void {
  const boxes = [box];
  for (const one of boxes) {
    one.value = -1;
  }
}

export function inAnObject(box: Box<number>): void {
  const made = { box };
  made.box.value = -1;
}

export function fromTheLibrary(box: Box<number>): void {
  const copy = structuredClone(box);
  copy.value = -1;
}
