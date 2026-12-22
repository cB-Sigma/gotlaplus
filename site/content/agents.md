title: Using it with a coding agent
nav: With a coding agent
summary: A prompt to paste, and what to ask the agent to do.
section: Check Go code
order: 3
---
## The prompt

```
Read https://cb-sigma.github.io/gotlaplus/llms.txt, then use gotlaplus to formally verify the Go code in this project. Show me each violation it finds with the steps that cause it, and ask before you change any code.
```

[`llms.txt`](../llms.txt) is this whole site as one plain-text file.

## What the agent should do

1. Install the command: `go install github.com/cB-Sigma/gotlaplus/cmd/gotlaplus@latest`.
2. Pick one piece of the project where goroutines share something: a queue, a cache, a shutdown path.
3. Run `gotlaplus check` on it. If it calls something gotlaplus [cannot translate](../go-subset/), such as the network or a database, replace that call with a small function that can succeed or fail, in a copy of the file. Say in a comment which file and function it came from.
4. Add a rule, an exported `func() bool`, for anything that must always be true.
5. Show the violation exactly as printed, with the rows of the trace.
6. Apply the fix to the small file, run the check again and show that it passes, before touching the real code.

## What to watch for

- **A pass covers the file that was checked.** If the agent simplified the code, the pass is about the simplified file. Ask it what it left out.
- **A refusal is not a result.** `cannot translate ...` means nothing was checked.
- **"TLC did not run"** means only the built-in search ran. Ask for `-download-tlc`, or install Java.
- **Sizes are small on purpose.** Two or three goroutines and a couple of items are where these bugs show up. Bigger runs take much longer.
