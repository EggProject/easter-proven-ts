import type { PositiveInteger, PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function fConditionMayFailWrong(values: number[], limit: PositiveOrZeroInteger): void { for (const value of values) { values.push(value); if (limit > 0) { break; } } }

export function fContinueInFrontWrong(values: number[], limit: PositiveInteger): void { for (const value of values) { values.push(value); if (value === 1) { continue; } if (limit > 0) { break; } } }

export function fFinallyGoesOnWrong(values: number[], limit: PositiveInteger): void { for (const value of values) { try { values.push(value); if (limit > 0) { break; } } finally { continue; } } }

export function fInAFinallyWrong(values: number[], isOpen: boolean): void { let limit = 1; try { if (isOpen) { limit = 0; throw new Error("x"); } } finally { for (const value of values) { values.push(value); if (limit > 0) { break; } } } }

export function fInnerBreakWrong(values: number[], limit: PositiveInteger): void { for (const value of values) { values.push(value); for (const other of [1, 2]) { if (limit > 0) { break; } } } }

export function fLimitChangesWrong(values: number[]): void { let limit = 0; for (const value of values) { values.push(value); if (limit > 0) { break; } limit = 0; } }

export function fThrowCaughtWrong(values: number[], limit: PositiveInteger): void { for (const value of values) { values.push(value); try { if (limit > 0) { throw new Error("stop"); } } catch { } } }
