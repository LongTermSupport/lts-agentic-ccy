package ccycheckout

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func reader(data string, err error) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		if name != File {
			return nil, errors.New("read " + name + ", not " + File)
		}
		return []byte(data), err
	}
}

func TestReadIsTheRecordedPathWithoutItsNewline(t *testing.T) {
	got, err := Read(reader("/srv/checkout\n", nil), noEnv)
	if err != nil || got != "/srv/checkout" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// A reader that only shows what a checkout says takes a missing record as a host with none; an
// unusable one is never that.
func TestOnlyAMissingRecordIsNotExist(t *testing.T) {
	if _, err := Read(reader("", fs.ErrNotExist), noEnv); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	if _, err := Read(reader("", errors.New("permission denied")), noEnv); errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unreadable: %v", err)
	}
}

func TestReadRefusesWhatIsNotAUsableRecord(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		err  error
		want string
	}{
		{"missing", "", fs.ErrNotExist, File + " is not there"},
		{"unreadable", "", errors.New("permission denied"), "permission denied"},
		{"empty", "\n", nil, File + " is empty"},
		{"relative", "checkout\n", nil, File + " holds 'checkout', which is not an absolute path"},
		{"two lines", "/a\n/b\n", nil, File + " holds more than one line"},
	} {
		_, err := Read(reader(tc.data, tc.err), noEnv)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "play-claude-yolo.yml") {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
