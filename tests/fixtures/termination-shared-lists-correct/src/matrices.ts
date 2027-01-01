// Rows, cells and pairs that a loop writes while it reads the list that holds them.
export function markAll(pairs: [string, string][]): void {
  for (const pair of pairs) {
    pair[1] = "read";
  }
}

export function clear(matrix: string[][]): void {
  for (const row of matrix) {
    for (let index = 0; index < row.length; index++) {
      row[index] = "";
    }
  }
}

export function clearByEntries(matrix: string[][]): void {
  for (const row of matrix) {
    for (const [index] of row.entries()) {
      row[index] = "";
    }
  }
}

export function transpose(rows: readonly (readonly string[])[]): string[][] {
  const columns: string[][] = [];
  for (const row of rows) {
    for (const [index, value] of row.entries()) {
      (columns[index] ??= []).push(value);
    }
  }
  return columns;
}

export function deepen(cube: string[][][]): void {
  for (const plane of cube) {
    for (const row of plane) {
      row.push("");
    }
  }
}
