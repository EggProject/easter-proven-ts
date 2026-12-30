interface Visitor { visit(value: number): void }
export function f(values: readonly number[], visitor: Visitor): void { for (const value of values) { visitor.visit(value); } }
