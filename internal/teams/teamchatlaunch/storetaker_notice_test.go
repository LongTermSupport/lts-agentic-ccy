package teamchatlaunch

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/seat"
)

// mintingCredential gives every take a token.
type mintingCredential struct{}

func (mintingCredential) Kind() seat.Kind { return seat.KindPassword }

func (mintingCredential) Mint(context.Context, seat.Bundle, seat.Secret) (seat.Secret, error) {
	return seat.ParseSecret("minted-token")
}

type reached struct{}

func (reached) Reach(context.Context, seat.Bundle) error { return nil }

func writePool(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (mintingCredential) Retire(context.Context, seat.Bundle, seat.Secret) error { return nil }

var errStreamGone = errors.New("stream gone")

// goneStream is a diagnostic stream that can no longer be written.
type goneStream struct{}

func (goneStream) Write([]byte) (int, error) { return 0, errStreamGone }

// takeableWorld is newStoreWorld with seat 2 of the pool placed, so a take of it succeeds.
func takeableWorld(t *testing.T, notices io.Writer) (storeWorld, seat.Take) {
	t.Helper()
	w := newStoreWorld(t)
	team := w.other.Team
	server := paths.ServerName(team)
	issuer, err := paths.ParseDigest("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := seat.Bundle{
		V: seat.BundleVersion, Team: team, ServerName: server,
		UserID: "@" + w.other.Name.String() + ":" + server, AdminID: "@admin:" + server,
		MainRoom: "!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ", BaseURL: "http://127.0.0.1:8448",
		DeviceID: paths.SeatDevice, IssuedMS: 1_700_000_000_000, Issuer: issuer,
	}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	pool := w.paths.PoolSeat(w.key, team, w.other.Name)
	writePool(t, pool.Password(), []byte("pool-password"))
	writePool(t, pool.Bundle(), bundle)

	cfg := w.cfg
	cfg.Credential, cfg.Reach = mintingCredential{}, reached{}
	w.taker = StoreTaker{Open: func() (*seat.Store, error) { return seat.Open(cfg) }, Notices: notices}
	return w, seat.Take{Seat: w.other, Session: mustSession(t, "s2"), State: seat.StateNoRoster}
}

// A released work ledger the take cannot trust is not carried and the seat still starts: the
// launcher says so on its diagnostic stream, or the loss is silent.
func TestStoreTakerSaysWhenAReleasedLedgerCannotBeCarried(t *testing.T) {
	var notices bytes.Buffer
	w, take := takeableWorld(t, &notices)
	released := filepath.Join(w.paths.ReleasedSessions(take.Session), take.Seat.Team.String()+"-00112233aabbccdd", "work.json")
	writePool(t, released, []byte("not a ledger"))

	if err := w.taker.TakeAll(t.Context(), []seat.Take{take}); err != nil {
		t.Fatalf("the seat must start whatever the released ledger holds: %v", err)
	}
	said := notices.String()
	if !strings.Contains(said, released) {
		t.Errorf("the notices %q do not name the released ledger %s", said, released)
	}
	if strings.Count(said, "\n") != 1 || !strings.HasSuffix(said, "\n") {
		t.Errorf("the notice is not one line of its own: %q", said)
	}
}

// A refused launch holds nothing, the seat whose notice could not be said included.
func TestStoreTakerReleasesTheSeatWhenTheNoticeCannotBeSaid(t *testing.T) {
	w, take := takeableWorld(t, goneStream{})
	released := filepath.Join(w.paths.ReleasedSessions(take.Session), take.Seat.Team.String()+"-00112233aabbccdd", "work.json")
	writePool(t, released, []byte("not a ledger"))

	if err := w.taker.TakeAll(t.Context(), []seat.Take{take}); !errors.Is(err, errStreamGone) {
		t.Fatalf("an unsaid notice: %v, want %v", err, errStreamGone)
	}
	if w.heldBy(t, take.Seat) {
		t.Fatal("the refused launch still holds the seat")
	}
}

func TestStoreTakerSaysNothingWhenThereIsNothingToSay(t *testing.T) {
	var notices bytes.Buffer
	w, take := takeableWorld(t, &notices)
	if err := w.taker.TakeAll(t.Context(), []seat.Take{take}); err != nil {
		t.Fatalf("a take with nothing released: %v", err)
	}
	if notices.Len() != 0 {
		t.Errorf("a notice for a take with nothing released: %q", notices.String())
	}
}
