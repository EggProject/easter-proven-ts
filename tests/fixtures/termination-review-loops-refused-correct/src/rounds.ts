export function switchEveryCorrect(given: readonly number[], mode: "a" | "b"): void { const queue: number[] = [...given]; while (queue.length > 0) { switch (mode) { case "a": queue.pop(); break; case "b": queue.shift(); break; } } }

export function conditionAndCorrect(text: string, limit: number): number { const p = /a/gu; let m: RegExpExecArray | null = null; let count = 0; while (count < limit && (m = p.exec(text)) !== null) { count += m.index > 100 ? 0 : 0; } return count; }
