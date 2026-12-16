package ccylaunch

import (
	"regexp"
	"strconv"
	"strings"
)

// plainFact is a value worth keeping: a word or a number, short. Anything else (an address, an
// identifier) may identify an account and is dropped.
var plainFact = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

// extraHeaders are the rate-limit headers kept beyond the figures, by the key each is kept under
// on the cache entry's optional fifth line.
var extraHeaders = []struct{ header, key string }{
	{"anthropic-ratelimit-unified-overage-status", "overage"},
	{"anthropic-ratelimit-unified-overage-disabled-reason", "overage-reason"},
	{"anthropic-ratelimit-unified-7d-surpassed-threshold", "surpassed7"},
	{"retry-after", "retry"},
}

// retrySeconds is a retry-after of whole seconds; the HTTP date form is not read.
var retrySeconds = regexp.MustCompile(`^[0-9]{1,7}$`)

// usageExtras is the fifth line of a cache entry: key=value pairs, space apart, of the headers
// above that held a plain value; "" when none did, and then the entry has no fifth line, so a
// reader that knows four lines sees what it always saw.
func usageExtras(raw []byte) string {
	found := map[string]string{}
	for l := range strings.SplitSeq(strings.ReplaceAll(string(raw), "\x00", ""), "\n") {
		name, value, ok := strings.Cut(strings.TrimSuffix(l, "\r"), ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if !plainFact.MatchString(value) {
			continue
		}
		for _, h := range extraHeaders {
			if _, seen := found[h.key]; !seen && strings.EqualFold(name, h.header) {
				found[h.key] = value
			}
		}
	}
	var pairs []string
	for _, h := range extraHeaders {
		if v, ok := found[h.key]; ok {
			pairs = append(pairs, h.key+"="+v)
		}
	}
	return strings.Join(pairs, " ")
}

// usageExtra is what the fifth line says of one name.
type usageExtra struct {
	overage, overageReason string
	pastMark               bool
	// retry is the seconds a refused answer said to wait, "" when it said none.
	retry string
}

// readExtras reads a fifth line; a pair it does not know, or a value that is not plain, is left.
func readExtras(text string) usageExtra {
	var e usageExtra
	for pair := range strings.FieldsSeq(text) {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || !plainFact.MatchString(value) {
			continue
		}
		switch key {
		case "overage":
			e.overage = value
		case "overage-reason":
			e.overageReason = value
		case "surpassed7":
			e.pastMark = value == "true"
		case "retry":
			if retrySeconds.MatchString(value) {
				e.retry = value
			}
		}
	}
	return e
}

// overageText is the overage line's text: the state, then its reason when there is one.
func (e usageExtra) overageText() string {
	if e.overageReason == "" {
		return e.overage
	}
	return e.overage + " (" + e.overageReason + ")"
}

// refusal reads when a refused answer may be tried again: the time fetched plus the wait it
// asked for. It is "" for an answer that was not a refusal, said no wait, or whose wait is over.
func refusal(code string, e usageExtra, fetched, now int64) string {
	if code != "429" || e.retry == "" {
		return ""
	}
	seconds, err := strconv.ParseInt(e.retry, 10, 64)
	if err != nil || fetched+seconds <= now {
		return ""
	}
	return strconv.FormatInt(fetched+seconds, 10)
}

// refusedText is the row's reason for a refusal with a wait: when to retry, in words.
func (r *usageReport) refusedText(retryAt string) string {
	return "REFUSED: at its limit, retry after " + strings.TrimPrefix(r.resetText(retryAt), "in ")
}

// retryKey is the JSON member for a refusal's retry time, and nothing for any other row.
func retryKey(row usageRow) string {
	if row.retryAt == "" {
		return ""
	}
	return `, "retry_at": ` + usageJSONTime(row.retryAt)
}

// extraKeys are the JSON members for the facts the API sent, and nothing for those it did not, so
// the report of an answer without them is exactly what it was.
func extraKeys(e usageExtra) string {
	var b strings.Builder
	if e.overage != "" {
		b.WriteString(`, "overage_status": ` + usageJSONString(e.overage))
	}
	if e.overageReason != "" {
		b.WriteString(`, "overage_disabled_reason": ` + usageJSONString(e.overageReason))
	}
	if e.pastMark {
		b.WriteString(`, "past_warning_mark": true`)
	}
	return b.String()
}
