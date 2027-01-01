export function closedCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; while (low <= high) { const middle = Math.floor((low + high) / 2); const value = values[middle]; if (value === undefined) { return -1; } if (value === wanted) { return middle; } if (value < wanted) { low = middle + 1; } else { high = middle - 1; } } return -1; }

export function openCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length; while (low < high) { const middle = Math.floor((low + high) / 2); const value = values[middle]; if (value !== undefined && value < wanted) { low = middle + 1; } else { high = middle; } } return low; }

export function upperCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; while (low < high) { const middle = Math.ceil((low + high) / 2); const value = values[middle]; if (value !== undefined && value <= wanted) { low = middle; } else { high = middle - 1; } } return low; }

export function distanceCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; while (low <= high) { const middle = low + Math.floor((high - low) / 2); const value = values[middle] ?? 0; if (value === wanted) { return middle; } if (value < wanted) { low = middle + 1; } else { high = middle - 1; } } return -1; }

export function distanceTruncOpenCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length; while (low < high) { const middle = low + Math.trunc((high - low) / 2); const value = values[middle] ?? 0; if (value < wanted) { low = middle + 1; } else { high = middle; } } return low; }

export function leaveCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; while (true) { if (low > high) { return -1; } const middle = Math.floor((low + high) / 2); const value = values[middle] ?? 0; if (value === wanted) { return middle; } if (value < wanted) { low = middle + 1; } else { high = middle - 1; } } }

export function forCorrect(values: readonly number[], wanted: number): number { for (let low = 0, high = values.length - 1; low <= high; ) { const middle = Math.floor((low + high) / 2); const value = values[middle] ?? 0; if (value === wanted) { return middle; } if (value < wanted) { low = middle + 1; } else { high = middle - 1; } } return -1; }

export function doCorrect(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; if (low > high) { return -1; } do { const middle = Math.floor((low + high) / 2); const value = values[middle] ?? 0; if (value === wanted) { return middle; } if (value < wanted) { low = middle + 1; } else { high = middle - 1; } } while (low <= high); return -1; }

export function answerCorrect(isEnough: (value: number) => boolean): number { let low = 0; let high = 1000; while (low < high) { const middle = Math.floor((low + high) / 2); if (isEnough(middle)) { high = middle; } else { low = middle + 1; } } return low; }

export function answerBestCorrect(isEnough: (value: number) => boolean): number { let low = 0; let high = 1000; let best = -1; while (low <= high) { const middle = Math.floor((low + high) / 2); if (isEnough(middle)) { best = middle; high = middle - 1; } else { low = middle + 1; } } return best; }

export function twoPointersCorrect(values: readonly number[]): number { let left = 0; let right = values.length - 1; let count = 0; while (left < right) { const one = values[left] ?? 0; const other = values[right] ?? 0; if (one + other > 4) { right -= 1; } else { left += 1; } count = (count + 1) % 7; } return count; }
