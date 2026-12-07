package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "ctrz",
	Short: "",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Run `ctrz help` for available commands")
	},
}

func Execute() {
	rootCmd.AddGroup(&cobra.Group{
		ID:    "observability",
		Title: "Observability",
	},
		&cobra.Group{
			ID:    "management",
			Title: "Container Management",
		})
	cobra.CheckErr(rootCmd.Execute())
}
