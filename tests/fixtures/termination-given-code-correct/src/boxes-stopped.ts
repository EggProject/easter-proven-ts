interface Box { set(value: number): void }
export function f(boxes: readonly Box[]): void { for (const box of boxes) { box.set(1); } }
