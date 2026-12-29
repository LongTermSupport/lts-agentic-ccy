## 15:40 · finding · — — documentation-only runs carry doc-links

Task 2.8 done. The push of `7b903f774`, which changes documentation alone, ran CI 52327862034:
both `go-qa` jobs (161839062588, 161839062614) ran `record`, `suppression`, `summary`, `docs`,
`ci` and `doc-links`, all passed. The run of a documentation-only push before the bump
(`e510a9eeb`, CI 52314080818) had no `doc-links`.
