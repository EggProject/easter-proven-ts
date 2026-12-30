export function innerExecWrong(text: string): void { const p = /a/gu; let m = p.exec(text); let i = 0; while (m) { do { m = p.exec(text); i = (i + 1) % 2; } while (i !== 0); } }

export function switchMissingWrong(given: readonly number[], mode: "a" | "b" | "c"): void { const queue: number[] = [...given]; while (queue.length > 0) { switch (mode) { case "a": queue.pop(); break; case "b": queue.shift(); break; } } }

export function breakInLabelWrong(given: readonly number[]): void { const queue: number[] = [...given]; while (queue.length > 0) { inner: { if (queue.length > 1) { break inner; } queue.pop(); } } }

export function chainWrong(given: readonly number[], other: { readonly step: (n: number | undefined) => void } | undefined): void { const queue: number[] = [...given]; while (queue.length > 0) { other?.step(queue.pop()); } }

export function conditionOrWrong(text: string, always: boolean): number { const p = /a/gu; let m: RegExpExecArray | null = null; let count = 0; while (always || (m = p.exec(text)) !== null) { count = m === null ? 0 : 1; } return count; }

export function fillCaughtWrong(limit: number): void { const list: number[] = []; if (!Number.isSafeInteger(limit)) { return; } while (list.length < limit) { try { list.push(1); list.length = 4294967295; } catch { list.length = 4294967295; } } }

export function caseFallsInWrong(given: readonly number[], mode: "a" | "b"): void { const queue: number[] = [...given]; while (queue.length > 0) { queue.pop(); switch (mode) { case "b": if (queue.length === 0) { return; } case "a": queue[0] = 1; break; default: } } }

export function finallyContinueWrong(queue: number[]): void { while (queue.length > 0) { try { queue.pop(); } finally { continue; } } }
