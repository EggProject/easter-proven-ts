import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";
class Base { public kept: number = 1; }
type Maker = new () => Base;
type Tag = (parts: TemplateStringsArray) => number;
function make(value: PositiveOrZeroNumber): Maker { return value > 5 ? Base : Base; }
function index(value: PositiveOrZeroNumber): number { return value > 5 ? 1 : 0; }
export function expression(): number { const it = new (class extends make(-1) {})(); return it.kept; }
export function declaration(): number { class Low extends make(-2) {} return new Low().kept; }
export function given(): Maker { return class extends make(-4) {}; }
export function method(steps: readonly (() => void)[]): void { steps[index(-1)]!(); }
export function made(makers: readonly Maker[]): Base { return new makers[index(-1)]!(); }
export function tagged(tags: readonly Tag[]): number { return tags[index(-1)]!`a`; }
export function optional(steps: readonly (() => void)[]): void { steps[index(-1)]?.(); }
export function twice(makers: readonly (() => Maker)[]): Base { return new (makers[index(-1)]!())(); }
export function inClass(steps: readonly (() => Maker)[]): Maker { return class extends (steps[index(-1)]!()) {}; }
export function order(steps: readonly ((value: number) => void)[]): PositiveInteger { let at = 1; steps[(at = -1) + 1]!(at = 0); return at; }
export function before(steps: readonly ((value: PositiveInteger) => void)[]): void { let at = 1; steps[(at = 0)]!(at); }
export function* yielded(): Generator<number, void, unknown> { yield index(-1); yield* [index(-1)]; }
