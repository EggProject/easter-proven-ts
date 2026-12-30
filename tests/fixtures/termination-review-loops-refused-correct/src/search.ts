export function fCountCorrect(text: string): number { let count = 0; let positionCountCorrect = 0; while ((positionCountCorrect = text.indexOf(",", positionCountCorrect)) !== -1) { count++; positionCountCorrect += 1; } return count; }

export function fFieldCorrect(box: { readonly text: string }): void { let at = box.text.indexOf("a"); while (at !== -1) { at = box.text.indexOf("a", at + 1); } }

export function fForEndCorrect(text: string): number { const end = text.indexOf(";"); let sumForEndCorrect = 0; for (let index = 0; index < end; index++) { sumForEndCorrect = index; } return sumForEndCorrect; }

export function fFromCorrect(text: string): void { let start = 0; while (true) { const at = text.indexOf("a", start); if (at === -1) { break; } start = at + 1; } }

export function fGuardedCorrect(text: string, needle: string): void { if (needle.length === 0) { return; } let atGuardedCorrect = text.indexOf(needle); while (atGuardedCorrect !== -1) { atGuardedCorrect = text.indexOf(needle, atGuardedCorrect + needle.length); } }

export function fInListCorrect(list: readonly number[]): void { let at = list.indexOf(1); while (at !== -1) { at = list.indexOf(1, at + 1); } }

export function fLeftByReturnCorrect(text: string): number { let last = -1; let fromLeftByReturnCorrect = 0; for (;;) { const at = text.indexOf(",", fromLeftByReturnCorrect); if (at === -1) { return last; } last = at; fromLeftByReturnCorrect = at + 1; } }

export function fLinesCorrect(lines: readonly string[]): string[] { const parts: string[] = []; for (const line of lines) { let from = 0; while (true) { const at = line.indexOf(",", from); if (at < 0) { parts.push(line.slice(from)); break; } parts.push(line.slice(from, at)); from = at + 1; } } return parts; }

export function fNestedCorrect(text: string): void { let from = 0; let endNestedCorrect = text.indexOf(";", from); while (endNestedCorrect !== -1) { let at = text.indexOf(",", from); while (at !== -1 && at < endNestedCorrect) { at = text.indexOf(",", at + 1); } from = endNestedCorrect + 1; endNestedCorrect = text.indexOf(";", from); } }

export function fOtherFieldCorrect(box: { readonly text: string; readonly seen: number[] }): void { let at = box.text.indexOf("a"); while (at !== -1) { box.seen.push(at); at = box.text.indexOf("a", at + 1); } }

export function fReplaceCorrect(text: string): string[] { const parts: string[] = []; let fromReplaceCorrect = 0; let atReplaceCorrect = text.indexOf(","); while (atReplaceCorrect >= 0) { parts.push(text.slice(fromReplaceCorrect, atReplaceCorrect)); fromReplaceCorrect = atReplaceCorrect + 1; atReplaceCorrect = text.indexOf(",", fromReplaceCorrect); } parts.push(text.slice(fromReplaceCorrect)); return parts; }

export function fSteppedCorrect(text: string): void { let at = text.indexOf("a"); while (at !== -1) { at++; at = text.indexOf("a", at); } }
