interface Grid { value: number; rows: Grid[][] }
function walk(grid: Grid): number { let sum = 0; for (const row of grid.rows) { for (const cell of row) { sum = walk(cell); } } return sum; }
const root: Grid = { value: 1, rows: [[]] };
function* rows(grid: Grid): Generator<Grid[], void, undefined> { yield* grid.rows; }
export function run(): number { for (const row of rows(root)) { row.push(root); } return walk(root); }
