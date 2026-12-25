package cmd

import (
	"fmt"
	"github.com/spf13/cobra"
)

func NewSecurityInfoCommand() *cobra.Command {
	return &cobra.Command{Use: "security-info", Hidden: true, RunE: func(_ *cobra.Command, _ []string) error { fmt.Println(`{"encryptionVersion":1}`); return nil }}
}
