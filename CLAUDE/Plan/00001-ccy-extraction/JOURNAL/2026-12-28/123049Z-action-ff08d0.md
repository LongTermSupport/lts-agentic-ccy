## 12:30 · action · — — doc-links cases fixed

Tasks 2.9 to 2.16 are done. The fixtures of 2.9 to 2.14 were red on both architectures first
(CI 52290095105). The first implementation run failed on formatting alone (CI 52292310016); the
formatted head was green (CI 52293065384). Two judgements worth knowing: inside a list an
indented line is still judged, so that no link a reader sees goes unjudged; and an anchor behind
a symlink or in a submodule is not judged (the repository has neither).
