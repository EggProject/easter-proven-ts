export class Door {
  private readonly made: PromiseWithResolvers<void> = Promise.withResolvers<void>();
  public open(): void { this.made.resolve(); }
}
