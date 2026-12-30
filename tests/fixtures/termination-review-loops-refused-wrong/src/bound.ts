export function fAddOtherKeyWrong(): void { const all = new Set<number>([1]); const addAddOtherKeyWrong = all.add.bind(all); for (const value of all) { addAddOtherKeyWrong(value + 1); } }

export function fPushInCallbackWrong(): void { const list: number[] = [1]; const putPushInCallbackWrong = list.push.bind(list); const runPushInCallbackWrong = (value: number): void => { putPushInCallbackWrong(value); }; for (const value of list) { runPushInCallbackWrong(value); } }

let keptPushOfEarlierCallWrong: ((value: number) => number) | undefined; let firstPushOfEarlierCallWrong: number[] = [];
export function fPushOfEarlierCallWrong(): void { const list: number[] = [1]; const putPushOfEarlierCallWrong = list.push.bind(list); if (keptPushOfEarlierCallWrong === undefined) { keptPushOfEarlierCallWrong = putPushOfEarlierCallWrong; firstPushOfEarlierCallWrong = list; } for (const value of firstPushOfEarlierCallWrong) { keptPushOfEarlierCallWrong(value); } }

const storedPushOfOtherObjectWrong: number[] = [1]; const otherPushOfOtherObjectWrong: number[] = []; const putPushOfOtherObjectWrong = otherPushOfOtherObjectWrong.push.bind(storedPushOfOtherObjectWrong);
export function fPushOfOtherObjectWrong(): void { for (const value of storedPushOfOtherObjectWrong) { putPushOfOtherObjectWrong(value); } }

const fromPushReplacedWrong: number[] = [1]; const storedPushReplacedWrong: number[] = []; storedPushReplacedWrong.push = (...values: number[]): number => fromPushReplacedWrong.push(...values); const putPushReplacedWrong = storedPushReplacedWrong.push.bind(storedPushReplacedWrong);
export function fPushReplacedWrong(): void { for (const value of fromPushReplacedWrong) { putPushReplacedWrong(value); } }

export function fPushToItselfIndexWrong(): number { const list = [1]; const putPushToItselfIndexWrong = list.push.bind(list); let lastPushToItselfIndexWrong = 0; for (let i = 0; i < list.length; i++) { lastPushToItselfIndexWrong = putPushToItselfIndexWrong(i); } return lastPushToItselfIndexWrong; }

export function fPushToItselfWrong(): number { const list = [1]; const putPushToItselfWrong = list.push.bind(list); let lastPushToItselfWrong = 0; for (const value of list) { lastPushToItselfWrong = putPushToItselfWrong(value); } return lastPushToItselfWrong; }

const storedPushToSecondNameWrong: number[] = [1]; const samePushToSecondNameWrong = storedPushToSecondNameWrong; const putPushToSecondNameWrong = samePushToSecondNameWrong.push.bind(samePushToSecondNameWrong);
export function fPushToSecondNameWrong(): void { for (const value of storedPushToSecondNameWrong) { putPushToSecondNameWrong(value); } }

const storedPushWithGivenArgumentWrong: number[] = [1]; const putPushWithGivenArgumentWrong = storedPushWithGivenArgumentWrong.push.bind(storedPushWithGivenArgumentWrong, 1);
export function fPushWithGivenArgumentWrong(): void { for (const value of storedPushWithGivenArgumentWrong) { putPushWithGivenArgumentWrong(); } }

export function fReassignedWrong(): void { const from: number[] = [1]; let listReassignedWrong: number[] = from; const putReassignedWrong = listReassignedWrong.push.bind(listReassignedWrong); listReassignedWrong = []; for (const value of from) { putReassignedWrong(value); } }
