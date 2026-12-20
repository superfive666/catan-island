package auth_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
)

func banAudit(id int64) store.AuditEntry {
	return store.AuditEntry{At: time.Now(), Action: "ban", TargetType: store.AuditUser,
		TargetID: strconv.FormatInt(id, 10), Outcome: store.OutcomeOK, IP: "127.0.0.1"}
}

// TestBannedLogin (A-44/45/46): a banned user cannot sign in by either path and no session row is created;
// a successful login stamps last_login_at; unban lets them back in.
func TestBannedLogin(t *testing.T) {
	is := newIssuer(t)
	v := auth.NewGoogleVerifier(oidc.ClientContext(ctx, is.srv.Client()), is.srv.URL, []string{"web-client"})
	o := storetest.Options(t)
	st := storetest.OpenWith(t, o)
	an, err := store.OpenAnalytics(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = an.Close() })
	svc := auth.NewService(st, v, time.Hour, true)

	dev, err := svc.LoginDev(ctx, "ada")
	if err != nil {
		t.Fatal(err)
	}
	if row, err := an.UserByID(ctx, dev.User.ID); err != nil || row.LastLoginAt == nil {
		t.Fatalf("last_login_at not set: %+v %v", row, err)
	}
	now := time.Now()
	good := is.token(t, "RS256", is.claims("web-client", now, now.Add(time.Hour)))
	g, err := svc.LoginGoogle(ctx, good)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []int64{dev.User.ID, g.User.ID} {
		if _, _, err := st.BanUser(ctx, id, "spam", banAudit(id)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Authenticate(ctx, dev.Token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("banned token accepted: %v", err)
	}
	if _, err := svc.LoginDev(ctx, "ada"); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("banned dev login: %v", err)
	}
	if _, err := svc.LoginGoogle(ctx, good); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("banned google login: %v", err)
	}
	if n, err := an.ActiveSessions(ctx, dev.User.ID, time.Now().Unix()); err != nil || n != 0 {
		t.Fatalf("banned login created a session: %d %v", n, err)
	}

	if _, err := st.UnbanUser(ctx, dev.User.ID, banAudit(dev.User.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoginDev(ctx, "ada"); err != nil {
		t.Fatalf("login after unban: %v", err)
	}
}
