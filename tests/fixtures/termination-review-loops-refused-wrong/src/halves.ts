export function closedLowStaysWrong(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; while (low <= high) { const middle = Math.floor((low + high) / 2); const value = values[middle]; if (value === undefined) { return -1; } if (value < wanted) { low = middle; } else { high = middle - 1; } } return -1; }

export function closedHighStaysWrong(values: readonly number[], wanted: number): number { let low = 0; let high = values.length - 1; while (low <= high) { const middle = Math.floor((low + high) / 2); const value = values[middle]; if (value === undefined) { return -1; } if (value < wanted) { low = middle + 1; } else { high = middle; } } return -1; }

export function openCeilWrong(values: readonly number[], wanted: number): number { let low = 0; let high = values.length; while (low < high) { const middle = Math.ceil((low + high) / 2); const value = values[middle]; if (value !== undefined && value < wanted) { low = middle + 1; } else { high = middle; } } return low; }

export function openLowStaysWrong(values: readonly number[], wanted: number): number { let low = 0; let high = values.length; while (low < high) { const middle = Math.floor((low + high) / 2); const value = values[middle]; if (value !== undefined && value < wanted) { low = middle; } else { high = middle; } } return low; }

export function distanceOpenWrong(values: readonly number[], wanted: number): number { let low = 0; let high = values.length; while (low < high) { const middle = low + Math.floor((high - low) / 2); const value = values[middle] ?? 0; if (value < wanted) { low = middle; } else { high = middle; } } return low; }

export function twoPointersStayWrong(values: readonly number[]): number { let left = 0; let right = values.length - 1; let count = 0; while (left < right) { const one = values[left] ?? 0; const other = values[right] ?? 0; if (one + other > 4) { right -= 1; } else if (one + other < 4) { left += 1; } count = (count + 1) % 7; } return count; }
