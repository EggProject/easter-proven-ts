export function run(): string {
  const list = [1];
  let text = "";
  for (const value of list) {
    text += JSON.stringify(list) + String(value);
  }
  return text;
}
