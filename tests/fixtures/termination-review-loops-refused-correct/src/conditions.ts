export function notEmptyCorrect(queue: number[]): void { while (!(queue.length === 0)) { queue.pop(); } }

export function keyLengthCorrect(queue: number[]): void { while (queue["length"] > 0) { queue.pop(); } }

export function keyLengthOwnCorrect(given: readonly number[]): void { const queue: number[] = [...given]; while (queue["length"] > 0) { queue.pop(); } }

export function writeFirstCorrect(queue: number[]): void { while (queue.length > 0) { queue[0] = 1; queue.shift(); } }

export function testCorrect(text: string): number { const p = /a/gu; let count = 0; while (p.test(text)) { count = (count + 1) % 7; } return count; }

export function leaveExecCorrect(text: string): number { const p = /a/gu; let count = 0; while (true) { const m = p.exec(text); if (m === null) { break; } count = (count + m.index) % 7; } return count; }

export function leaveExecReturnCorrect(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); if (!m) { return count; } count = (count + m.index) % 7; } }

export function leaveExecElseCorrect(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); if (m !== null) { count = (count + m.index) % 7; } else { return count; } } }

export function leaveOuterCorrect(text: string): number { let count = 0; outer: for (const part of text.split(",")) { const p = /a/gu; for (;;) { const m = p.exec(part); if (m === null) { continue outer; } count = (count + 1) % 7; } } return count; }

export function leaveShiftCorrect(given: readonly number[]): number { const queue: number[] = [...given]; let sum = 0; while (true) { const next = queue.shift(); if (next === undefined) { break; } sum = (sum + next) % 7; } return sum; }

export function leaveShiftParameterCorrect(queue: number[]): number { let sum = 0; while (true) { const next = queue.shift(); if (next === undefined) { break; } sum = (sum + next) % 7; } return sum; }

export function leaveShiftFirstCorrect(given: readonly number[]): number { const queue: number[] = [...given]; let next: number | undefined = queue.shift(); let sum = 0; for (;;) { if (next === undefined) { return sum; } sum = (sum + next) % 7; next = queue.shift(); } }

export function leaveLengthCorrect(queue: number[]): void { while (true) { if (queue.length === 0) { return; } queue.pop(); } }

export function leaveLengthOwnCorrect(given: readonly number[]): void { const queue: number[] = [...given]; while (true) { if (queue.length === 0) { return; } queue.pop(); } }

export function leaveLengthOwnBehindCorrect(given: readonly number[]): void { const queue: number[] = [...given]; while (true) { queue.pop(); if (queue.length === 0) { return; } } }

export function leaveFillCorrect(): number { const list: number[] = []; while (true) { if (list.length >= 10) { return list.length; } list.push(1); } }

export function fallbackIndexCorrect(text: string): void { let at = text.indexOf("a"); while (!(at < 0)) { at = text.indexOf("a", at + 1); } }

export function leaveSearchCorrect(text: string): number { let at = -1; let count = 0; while (true) { at = text.indexOf("a", at + 1); if (at === -1) { break; } count = (count + 1) % 7; } return count; }
