// What a bound get gives is an object of the program, and a write to it joins the lists.
interface Box {
  kept: string[];
}
export function run(names: string[]): void {
  const box: Box = { kept: [] };
  const all = new Map<string, Box>([["a", box]]);
  const take = all.get.bind(all);
  const got = take("a");
  if (got !== undefined) {
    got.kept = names;
  }
  for (const name of names) {
    box.kept.push(name);
  }
}
