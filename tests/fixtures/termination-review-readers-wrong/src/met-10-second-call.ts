class Numbers {
  *upTo(count: number): Generator<number> {
    for (let index = 0; index < count; index++) {
      yield index;
    }
  }
}
function few(): number {
  return [...new Numbers().upTo(3)].length;
}
function all(numbers: Numbers): number {
  let sum = 0;
  for (const value of numbers.upTo(Infinity)) {
    sum += value;
  }
  return sum;
}
console.log(few());
all(new Numbers());

export {};
