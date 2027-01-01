export function f(values: readonly number[], visit: (box: { n: number }) => void): void { const box = { n: 0 }; for (const _value of values) { while (box.n < 3) { box.n += 1; visit(box); } } }
