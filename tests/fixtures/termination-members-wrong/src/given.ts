// The program itself gives each function the list that the getter or the setter of the
// object enlarges, so no emitted count is needed to see that the loop never ends.

import {
  all,
  AddsToItsOwnSet,
  CallsAFunction,
  measure,
  ownSet,
  ReadsAnotherGetter,
  weigh,
} from "./getters";
import {
  ChoiceAdds,
  chosenOnes,
  collected,
  ElementAdds,
  GetterAdds,
  read,
  readByAddition,
  readByAdditionWithAnIndex,
  readByChoice,
  readByPattern,
  readByPatternWithAnIndex,
  readOnes,
  readWithAnIndex,
  SetterAdds,
  written,
  writtenByForOf,
  writtenByIncrement,
  writtenByIncrementWithAnIndex,
  writtenByName,
  writtenByPattern,
  writtenOnes,
} from "./reads-and-writes";
import { byRest, byRestWithAnIndex, bySpread, bySpreadWithAnIndex, byTypeOfTheLibrary, failure, failures, literal, names } from "./unnamed-fields";

export function giveGetters(): void {
  weigh(all, new CallsAFunction());
  measure(all, new ReadsAnotherGetter());
  ownSet(all, new AddsToItsOwnSet(all));
}

export function giveRead(): void {
  read(readOnes, new GetterAdds());
  readWithAnIndex(readOnes, new GetterAdds());
  readByPattern(readOnes, new GetterAdds());
  readByPatternWithAnIndex(readOnes, new GetterAdds());
  readByAddition(readOnes, new GetterAdds());
  readByAdditionWithAnIndex(readOnes, new GetterAdds());
  readByChoice(chosenOnes, new ChoiceAdds());
}

export function giveWritten(): void {
  written(writtenOnes, new SetterAdds());
  writtenByIncrement(writtenOnes, new SetterAdds());
  writtenByIncrementWithAnIndex(writtenOnes, new SetterAdds());
  writtenByPattern(writtenOnes, new SetterAdds());
  writtenByForOf(writtenOnes, new SetterAdds());
  writtenByName(collected, new ElementAdds(), "size");
}

export function giveUnnamed(): void {
  bySpread(names, literal);
  bySpreadWithAnIndex(names, literal);
  byRest(names, literal);
  byRestWithAnIndex(names, literal);
  byTypeOfTheLibrary(failures, failure);
}
