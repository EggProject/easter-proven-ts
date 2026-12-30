export function tableLengthReadLaterWrong(row: number[]): number { row.push(2); const { length } = row; row.push(3); if (length === row.length) { return 1; } let atLengthReadLaterWrong = 0; while (atLengthReadLaterWrong !== length) { atLengthReadLaterWrong += 2; } return atLengthReadLaterWrong; }

export function tableLengthRisesWrong(row: readonly number[]): void { let { length } = row; for (let at: number = 0; at < length; at += 1) { length += 1; } }
