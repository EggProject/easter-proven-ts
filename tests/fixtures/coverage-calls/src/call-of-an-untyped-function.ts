export function called(run: Function): void {
  run(-1);
}
export function calledAny(run: any): void {
  run(-1);
}
export function made(Shop: any): void {
  new Shop(-1);
}
export function tagged(tag: any): void {
  tag`tea`;
}
export function typed(run: (price: number) => void): void {
  run(-1);
}
