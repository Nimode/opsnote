package cmd

import (
	"github.com/pocketbase/pocketbase/core"
	"testing"
)

func TestMFAResetRevokesSessionsAndPreservesMailbox(t *testing.T) {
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
	admin.SetEmail("recovery@example.test")
	admin.SetPassword("Recovery-Fixture-2026!")
	if err := pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	key := admin.TokenKey()
	c.MFA.Enabled = true
	c.OTP.Enabled = true
	if err := pb.Save(c); err != nil {
		t.Fatal(err)
	}
	command := NewMFAResetCommand(pb)
	if err := command.RunE(command, nil); err != nil {
		t.Fatal(err)
	}
	c, _ = pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if c.MFA.Enabled || c.OTP.Enabled {
		t.Fatal("MFA recovery did not disable both factors")
	}
	admin, _ = pb.FindRecordById(core.CollectionNameSuperusers, admin.Id)
	if admin.TokenKey() == key || admin.Email() != "recovery@example.test" || !admin.ValidatePassword("Recovery-Fixture-2026!") {
		t.Fatal("recovery failed to revoke sessions or changed login credentials")
	}
}
