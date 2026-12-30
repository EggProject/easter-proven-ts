function grow(on: number[]): void { Reflect.set(on, on.length, 1); }
export function run(): number { const list: number[] = [1, 2]; for (const one of list) { void one; grow(list); } return list.length; }
