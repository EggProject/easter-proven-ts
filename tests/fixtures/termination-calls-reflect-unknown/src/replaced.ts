// A program that puts its own function in the place of Reflect.apply.
function one(): number {
  return 1;
}
export function replaced(): number {
  return Reflect.apply(one, undefined, []);
}
Reflect.apply = (): number => replaced();
