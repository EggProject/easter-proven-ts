export function all(list: readonly number[], counter: { count: number }): void { for (let i = 0; i < list.length; i++) { counter.count += 1; } }
export function half(list: readonly number[], counter: { count: number }): void { for (let i = 0; i < list.length / 2; i++) { counter.count += 1; } }
export function less(list: readonly number[], counter: { count: number }): void { for (let i = 0; i < list.length - 1; i++) { counter.count += 1; } }
export function pairs(list: readonly number[], counter: { count: number }): void { for (let i = 0; i < 2 * list.length; i++) { counter.count += 1; } }
export function sum(list: readonly number[], other: readonly number[], counter: { count: number }): void { for (let i = 0; i < list.length + other.length; i++) { counter.count += 1; } }
export default { half };
