let grow: boolean = false;
const list: number[] = [1, 2];
Object.setPrototypeOf(list, Object.create(Array.prototype, { [Symbol.iterator]: { value: function* (): Generator<number, void> { while (true) { yield 1; } } } }));
export function run(): number { let sum = 0; for (const one of list) { sum += one + (list[0] ?? 0); if (grow) { list.push(1); } } return sum; }
