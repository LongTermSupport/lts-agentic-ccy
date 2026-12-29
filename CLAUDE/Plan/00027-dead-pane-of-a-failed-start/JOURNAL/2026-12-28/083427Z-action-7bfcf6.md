## 08:34 · action · — — Task 4.4.16 pinned

Task 4.4.16 needs no code change: `restore.Judge` and `screen.Classify` already read the last
line, so a held pane with claude's drawn input box above it reads as ended.
`TestAHeldPaneWithClaudesScreenAboveReadsAsEnded` pins it (`0ae581e2c`).

Red under a plant (`69a38e335`, run `52256358734`, both architectures): the new test and
`TestClassifyPrecedenceNamesTheScreensThatAreNotStuck`. Taken out in `f4786c0c9`, tree equal to
the pre-plant tree. An earlier plant (`d20ad62cf`) proved nothing: the analyzers refused it and
the test stage did not run.
