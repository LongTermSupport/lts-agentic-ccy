## 20:52 · action · —

Task 3.3: `ccy-sessions --list` puts a line under a session whose container's image labels differ
from the installed release's context hash or container version. The labels come from the engine's
listing of the container; the installed values from the build context. Tested with current, old,
unlabelled, Go-only and changed-content images; the tests were seen failing with the labels unread.
