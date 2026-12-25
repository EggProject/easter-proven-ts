# The assignment of the two reviews

Two fresh agents get it, separately, for the same commit. Neither of them wrote anything of the pages, changes a file, or sees the verdict of the other. With the assignment they get: the path of the clone, the complete hash of the commit, the list of the changed pages, the command that runs the tool on a test, and the instruction to keep all their own files in a new folder, made with `mktemp -d "<temp folder>/<project>-XXXXXX"` and deleted by its full path. Agents of one session share its scratchpad, and there they overwrite and delete the files of each other. They do not get the opinion of the author or an earlier verdict.

**The first round reads every changed page as a whole. From the second round on, both read only the sentences that changed since the last round, and the assignment names the commit of that round.** The review of the truth then also reads the sentences about the same thing, on every page, because a repair in one place can make another place false. When the code changed since the last round, it reads the sentences about that code as well.

## 1. Truth

- Look up every statement in the code, in a test or in a run, and name the place (file and line, or command and output). Another description is no source.
- Compare every example with the linked test, and run it; match the error message with the output letter by letter.
- For every example of "correct code", check that it really passes without an error.
- Look for what the page does not say: a limit, an exception or a condition without which the reader would write wrong code.
- Open every link: its target exists and says what the page states about it.
- Look for defects of the tool that the change adds to a page. A new list or table of them is an error, and so is a sentence about a defect without the link to its open issue.

## 2. Text

- Check every row of the table "The rules of the text" in SKILL.md on every sentence, and run the script too.
- Put yourself in the place of the reader: you know only this one page and have to repair a failed build, or, when the page is about the tool's own code, have to change that code. Write down where you would get stuck and what is missing.
- Check the structure ("The structure of a page"), and whether a human understands it too.
- For a sentence to delete, quote the sentence; for one to repair, give the repaired sentence too.

## The verdict

Both return this: the complete hash of the commit, `ACCEPTED` or `CHANGES REQUIRED`, and for each error the page, the line, the error and the evidence. Only three kinds of sentence are an error:

1. a false one, also an example or an output that a run does not give;
2. one that misleads: the reader decides wrongly although each word is right. A new list of defects, and a sentence about a defect without the link to its open issue, belong here;
3. one that hides the solution: the reader does not find or does not understand how to repair the build or, on a page about the tool's own code, how to change that code.

Everything else, such as a matter of style, is a remark. It rejects nothing and causes no new round. `ACCEPTED` can be given only when no error is open. What the reviewer could not check is listed separately.
