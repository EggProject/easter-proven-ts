interface Tree { readonly children: readonly Tree[] }

function ofAnotherFile(tree: Tree): number { return tree.children.map(ofAnotherFile).length; }
export { ofAnotherFile };
