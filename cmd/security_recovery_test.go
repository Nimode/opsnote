package cmd

import (
	"github.com/pocketbase/pocketbase/core"
	"testing"
)

func TestOfflinePasswordReset(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	c, err := pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	admin := core.NewRecord(c)
	admin.SetEmail("admin@opsnote.local")
	admin.SetPassword("Initial-Fixture-Admin-2026!")
	if err = pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	token := admin.TokenKey()
	c.MFA.Enabled = true
	c.OTP.Enabled = true
	if err = pb.Save(c); err != nil {
		t.Fatal(err)
	}
	if resetPassword(pb, "admin", "1234567890") == nil {
		t.Fatal("accepted weak password")
	}
	pass := "Replacement-Fixture-2026!"
	if err = resetPassword(pb, "admin", pass); err != nil {
		t.Fatal(err)
	}
	admin, err = pb.FindRecordById(core.CollectionNameSuperusers, admin.Id)
	if err != nil || !admin.ValidatePassword(pass) || admin.TokenKey() == token || !admin.Collection().MFA.Enabled {
		t.Fatal("password reset failed or changed MFA")
	}
}
