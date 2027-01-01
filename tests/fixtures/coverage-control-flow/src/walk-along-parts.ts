interface Branch {
  readonly twigs: readonly Branch[];
}

function countBranches(branch: Branch): number {
  let total = 1;
  for (const twig of branch.twigs) {
    total = total + countBranches(twig);
  }
  return total;
}

export function counted(): number {
  return countBranches({ twigs: [{ twigs: [] }, { twigs: [] }] });
}

export function countedWrong(): number {
  const twigs: Branch[] = [];
  const branch: Branch = { twigs };
  twigs.push(branch);
  return countBranches(branch);
}

export const exportedTwigs: Branch[] = [];
const exportedBranch: Branch = { twigs: exportedTwigs };

export function countedOutsideWrong(): number {
  return countBranches(exportedBranch);
}
