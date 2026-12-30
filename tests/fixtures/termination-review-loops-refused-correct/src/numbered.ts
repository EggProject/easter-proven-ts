export function fFunctionForEachCorrect(list: number[]): void { list.forEach((value: number): void => { list[4] = value; }); }

function* eachGeneratorCorrect(list: number[]): Generator<number, void, unknown> { for (const value of list) { yield value; } }
export function fGeneratorCorrect(list: number[]): void { for (const value of eachGeneratorCorrect(list)) { list[5] = value; } }

export function fOwnListCorrect(): number { const list = [1, 2]; let lastOwnListCorrect = 0; for (const value of list) { list[7] = value; lastOwnListCorrect = value; } return lastOwnListCorrect; }

export function fRowsCorrect(rows: number[][]): void { for (const row of rows) { for (const value of row) { row[0] = value; } } }

export function fTakenAndWrittenCorrect(list: number[]): void { for (const value of list) { list.pop(); list[4] = value; } }

export function fViewsCorrect(list: number[]): void { for (const [place, value] of list.entries()) { list[4] = value + place; } }

export function fWrittenElementCorrect(list: number[]): void { for (const value of list) { list[4] = value; } }

function putWrittenInAFunctionCorrect(list: number[], value: number): void { list[3] = value; }
export function fWrittenInAFunctionCorrect(list: number[]): void { for (const value of list) { putWrittenInAFunctionCorrect(list, value); } }
