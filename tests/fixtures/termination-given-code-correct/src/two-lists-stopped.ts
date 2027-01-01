export function f(one: number[], other: number[], visit: (value: number) => void): void { for (let index = 0; index < one.length; index++) { visit(index); other.push(index); } }
