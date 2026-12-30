function fAliasGrowsWrong(list: number[], other: number[]): void { let at = list.indexOf(1); while (at !== -1) { other.push(1); at = list.indexOf(1, at + 1); } }
export function runAliasGrowsWrong(): void { const list = [1]; fAliasGrowsWrong(list, list); }

export function fConstantStartWrong(text: string): void { let at = 0; while (at !== -1) { at = text.indexOf("a", 0); } }

export function fEmptyNeedleLengthWrong(text: string, needle: string): void { let at = text.indexOf(needle); while (at !== -1) { at = text.indexOf(needle, at + needle.length); } }

export function fEmptyNeedleWrong(text: string, needle: string): void { let at = text.indexOf(needle); while (at !== -1) { at = text.indexOf(needle, at + 1); } }

export function fFieldGrowsWrong(box: { text: string }): void { let at = box.text.indexOf("a"); while (at !== -1) { box.text = box.text + "aa"; at = box.text.indexOf("a", at + 1); } }

export function fFromSamePlaceWrong(text: string): void { let start = 0; while (true) { const at = text.indexOf("a", start); if (at === -1) { break; } start = at; } }

export function fHalfStepWrong(text: string): void { let at = text.indexOf("a"); while (at !== -1) { at = text.indexOf("a", at + 0.5); } }

export function fLastIndexBelowZeroWrong(text: string): void { let at = text.lastIndexOf("a"); while (at !== -1) { at = text.lastIndexOf("a", at - 1); } }

export function fLastIndexWrong(text: string): void { let at = text.lastIndexOf("a"); while (at !== -1) { at = text.lastIndexOf("a", at); } }

export function fListGrowsWrong(list: number[]): void { let at = list.indexOf(1); while (at !== -1) { at = list.indexOf(1, at + 1); list.push(1); } }

export function fListStartBelowZeroWrong(list: readonly number[]): void { let at = list.indexOf(1); while (at !== -1) { at = list.indexOf(1, at - 1); } }

export function fListTextUnionWrong(list: readonly number[], start: number): void { let at = list.indexOf(1, start); while (at !== -1) { at = list.indexOf(1, at + start); } }

export function fNeedleChangesWrong(text: string, first: string): void { let needle = first; if (needle.length === 0) { return; } let atNeedleChangesWrong = text.indexOf(needle); while (atNeedleChangesWrong !== -1) { atNeedleChangesWrong = text.indexOf(needle, atNeedleChangesWrong + needle.length); needle = ""; } }

export function fNeedleLongerStepWrong(text: string, needle: string, step: string): void { if (needle.length === 0) { return; } let atNeedleLongerStepWrong = text.indexOf(needle); while (atNeedleLongerStepWrong !== -1) { atNeedleLongerStepWrong = text.indexOf(needle, atNeedleLongerStepWrong + step.length); } }

export function fNotAskedWrong(text: string): void { let at = 0; while (at < 100) { at = text.indexOf("a", at + 1); } }

export function fOtherTextWrong(texts: readonly string[]): void { let at = 0; let turnOtherTextWrong = 0; while (at !== -1) { turnOtherTextWrong = 1 - turnOtherTextWrong; const textOtherTextWrong = texts[turnOtherTextWrong] ?? ""; at = textOtherTextWrong.indexOf("a", turnOtherTextWrong); } }

export function fPositionBelowZeroWrong(list: readonly number[]): void { let from = -3; while (from < 3) { const at = list.indexOf(1, from); from = at - 3; } }

export function fStartsAgainWrong(text: string): void { let from = 0; while (true) { const at = text.indexOf("a", from); if (at === -1) { from = 0; } else { from = at + 1; } } }

export function fSteppedBackWrong(text: string): void { let at = text.indexOf("a"); while (at !== -1) { at--; at = text.indexOf("a", at); } }

export function fTextGrowsWrong(start: string): void { let text = start; let fromTextGrowsWrong = 0; while (true) { const at = text.indexOf("a", fromTextGrowsWrong); if (at === -1) { break; } fromTextGrowsWrong = at + 1; text = text + "a"; } }
