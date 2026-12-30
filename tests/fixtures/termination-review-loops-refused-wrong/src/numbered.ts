export function fAlsoPushedWrong(list: number[]): void { for (const value of list) { list[0] = value; list.push(value); } }

export function fConstantPlaceWrong(list: number[]): void { for (const value of list) { const place = list.length; list[place] = value; } }

function* eachGeneratorWrong(list: number[]): Generator<number, void, unknown> { for (const value of list) { yield value; } }
export function fGeneratorWrong(list: number[]): void { for (const value of eachGeneratorWrong(list)) { list[list.length] = value; } }

export function fWrittenAtAVariableWrong(list: number[]): void { let place = 2; for (const value of list) { list[place] = value; place += 1; } }

export function fWrittenBehindTheLengthWrong(list: number[]): void { for (const value of list) { list[list.length] = value; } }

function putWrittenInAFunctionBehindWrong(list: number[], place: number, value: number): void { list[place] = value; }
export function fWrittenInAFunctionBehindWrong(list: number[]): void { for (const value of list) { putWrittenInAFunctionBehindWrong(list, 3, value); putWrittenInAFunctionBehindWrong(list, list.length, value); } }
