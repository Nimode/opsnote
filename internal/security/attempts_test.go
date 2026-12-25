package security

import (
	"errors"
	"github.com/pocketbase/pocketbase/core"
	"testing"
	"time"
)

func attemptTestApp(t *testing.T) (*core.BaseApp, string) {
	t.Helper()
	t.Setenv("CERTIMATE_ADMIN_USERNAME", "admin")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "Fixture-Password-Safe-42")
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() {
		if s, ok := pb.Store().Get(auditStoreKey).(*auditStore); ok {
			s.close()
		}
		_ = pb.ResetBootstrapState()
	})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	if err := initAttemptStore(pb); err != nil {
		t.Fatal(err)
	}
	admin, err := pb.FindFirstRecordByData(core.CollectionNameSuperusers, "email", "admin@opsnote.local")
	if err != nil {
		t.Fatal(err)
	}
	return pb, admin.Id
}
func TestAccountAttemptsCooldownAndRecovery(t *testing.T) {
	pb, key := attemptTestApp(t)
	a := &attempts{}
	now := time.Now()
	for i := 0; i < 5; i++ {
		release, err := a.begin(pb, key, now)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	if _, err := a.begin(pb, key, now); !errors.Is(err, errLoginLimited) {
		t.Fatal("account limit not applied")
	}
	for i := 0; i < 3000; i++ {
		release, err := a.begin(pb, "", now)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	restarted := &attempts{}
	if _, err := restarted.begin(pb, key, now); !errors.Is(err, errLoginLimited) {
		t.Fatal("cooldown lost after new guard or unknown identity flood")
	}
	release, err := restarted.begin(pb, key, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	release()
	if err := a.success(pb, key); err != nil {
		t.Fatal(err)
	}
	row, err := readAttempt(pb, key)
	if err != nil || row.Failures != 0 {
		t.Fatal("successful login did not reset failures")
	}
}
func TestAccountAdmissionAndGlobalConcurrency(t *testing.T) {
	pb, key := attemptTestApp(t)
	a := &attempts{}
	release, err := a.begin(pb, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.begin(pb, key, time.Now()); !errors.Is(err, errLoginLimited) {
		t.Fatal("concurrent account check admitted")
	}
	release()
	releases := []func(){}
	for i := 0; i < 4; i++ {
		r, err := a.begin(pb, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, r)
	}
	if _, err := a.begin(pb, "", time.Now()); !errors.Is(err, errLoginLimited) {
		t.Fatal("global concurrency bound bypassed")
	}
	for _, r := range releases {
		r()
		r()
	}
}
