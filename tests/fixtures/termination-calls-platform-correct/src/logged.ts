// The object that is logged has no method that console.log can call.
export class Item {
  readonly price: number = 1;
  show(): void {
    console.log(this, this.price);
  }
}
