import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";
class Base { public kept: number = 1; }
type Maker = new () => Base;
function make(value: PositiveOrZeroNumber): Maker { return value > 5 ? Base : Base; }
function index(value: PositiveOrZeroNumber): number { return value > 5 ? 1 : 0; }
const key: unique symbol = Symbol("key");
export function expression(): number { const it = new (class extends make(1) {})(); return it.kept; }
export function order(steps: readonly ((value: PositiveInteger) => void)[]): PositiveInteger { let at = 0; steps[(at = 1) - 1]!(at); return at; }
export function fields(): number { class Named { public [key]: number = 1; public *[Symbol.iterator](): Generator<number, void, unknown> { yield 1; } } const made = new Named(); return made[key]; }
export function* yielded(): Generator<number, void, unknown> { yield index(1); yield* [index(6)]; }
export function tagged(tags: readonly ((parts: TemplateStringsArray, read: (list: readonly number[]) => number) => number)[]): number { return tags[0]!`${(list: readonly number[]): number => list.length}`; }
export function counted(steps: readonly (() => void)[]): void { let at: number = 0; while (at < 3) { steps[at++]!(); } }
export default { expression, fields };
