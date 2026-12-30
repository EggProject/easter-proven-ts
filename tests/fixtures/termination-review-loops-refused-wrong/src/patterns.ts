export function fControlAnyNumberWrong(text: string): number { const pattern = /\cA*|\"/g; let countControlAnyNumberWrong = 0; while (pattern.test(text)) { countControlAnyNumberWrong = 1; } return countControlAnyNumberWrong; }

export function fHarmlessEscapeAnyNumberWrong(text: string): string { const pattern = /\"*/g; let lastHarmlessEscapeAnyNumberWrong = ""; for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) { lastHarmlessEscapeAnyNumberWrong = found[0]; } return lastHarmlessEscapeAnyNumberWrong; }

export function fPairAnyNumberWrong(text: string): string { const pattern = /\ud83d\ude00*/gu; let lastPairAnyNumberWrong = ""; for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) { lastPairAnyNumberWrong = found[0]; } return lastPairAnyNumberWrong; }
