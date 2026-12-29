export function keyLengthWrong(queue: number[]): void { while (queue["length"] > 0) { queue.pop(); queue.push(1); } }

export function writeBehindWrong(queue: number[]): void { while (queue.length > 0) { queue.shift(); queue[0] = 1; } }

export function writeSecondWrong(queue: number[]): void { while (queue.length > 0) { queue[1] = 1; queue.shift(); } }

export function testWithoutFlagWrong(text: string): number { const p = /a/u; let count = 0; while (p.test(text)) { count = (count + 1) % 7; } return count; }

export function testEmptyWrong(text: string): number { const p = /a*/gu; let count = 0; while (p.test(text)) { count = (count + 1) % 7; } return count; }

export function testIndexBackWrong(text: string): number { const p = /a/gu; let count = 0; while (p.test(text)) { p.lastIndex = 0; count = (count + 1) % 7; } return count; }

export function testOtherTextWrong(text: string): number { const p = /a/gu; let count = 0; let now = text; while (p.test(now)) { now = "b" + now; count = (count + 1) % 7; } return count; }

export function testNegatedWrong(text: string): number { const p = /a/gu; let count = 0; while (!p.test(text)) { count = (count + 1) % 7; } return count; }

export function leaveExecContinueWrong(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); if (m === null) { count = (count + 1) % 7; continue; } count = (count + m.index) % 7; } }

export function leaveExecBehindContinueWrong(text: string, skip: boolean): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); if (skip) { count = (count + 1) % 7; continue; } if (m === null) { return count; } } }

export function leaveInnerWrong(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); for (const one of [1]) { if (m === null) { break; } count = (count + one) % 7; } } }

export function leaveCaughtWrong(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); try { if (m === null) { throw new Error("x"); } } catch { count = (count + 1) % 7; } } }

export function leaveFinallyWrong(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); try { if (m === null) { break; } } finally { count = (count + 1) % 7; continue; } } return count; }

export function leaveLabelWrong(text: string): number { const p = /a/gu; let count = 0; for (;;) { const m = p.exec(text); one: { if (m === null) { break one; } count = (count + 1) % 7; } } }

export function leaveShiftOtherWrong(given: readonly number[], other: number | undefined): number { const queue: number[] = [...given]; let sum = 0; while (true) { const next = queue.shift(); if (other === undefined) { break; } sum = (sum + (next ?? 0)) % 7; } return sum; }

export function leaveShiftDefaultWrong(given: readonly number[]): number { const queue: number[] = [...given]; let sum = 0; while (true) { const next: number | undefined = queue.shift() ?? 1; if (next === undefined) { break; } sum = (sum + next) % 7; } return sum; }

export function leaveShiftFilledWrong(given: readonly number[]): number { const queue: number[] = [...given]; let sum = 0; while (true) { const next = queue.shift(); if (next === undefined) { break; } queue.push(next); sum = (sum + next) % 7; } return sum; }

export function leaveLengthOneWrong(queue: number[]): void { while (true) { if (queue.length === 1) { return; } queue.splice(0, 2); } }

export function leaveFillWrong(): number { const list: number[] = []; while (true) { if (list.length >= 10) { list.length = 0; } list.push(1); } }

export function leaveLongerTextWrong(start: string): number { let text = start; let count = 0; while (true) { const old = text; text = ""; if (text.length > 5) { return count; } text = old + "x"; count = (count + 1) % 7; if (text.length > 1000) { text = text.slice(0, 3); } } }

export function leaveSearchSameWrong(text: string): number { let at = -1; let count = 0; while (true) { at = text.indexOf("a", at); if (at === -1) { break; } count = (count + 1) % 7; } return count; }
