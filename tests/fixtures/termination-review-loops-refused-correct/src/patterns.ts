export function fControlOrQuoteCorrect(text: string): number { const pattern = /\cA|\"/g; let countControlOrQuoteCorrect = 0; while (pattern.test(text)) { countControlOrQuoteCorrect = 1; } return countControlOrQuoteCorrect; }

export function lastOneTwoUnicodeEscapesCorrect(text: string): string { const pattern = /\u0061\u0062*/gu; let lastTwoUnicodeEscapesCorrect = ""; for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) { lastTwoUnicodeEscapesCorrect = found[0]; } return lastTwoUnicodeEscapesCorrect; }
