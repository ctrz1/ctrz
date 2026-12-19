//go:build linux

package cmd

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ctrz/proc"
	"ctrz/spec"
	"ctrz/utils"

	"github.com/spf13/cobra"
)

var startDashboardCmd = &cobra.Command{
	Use:   "start",
	Short: "Start ctrz admin dashboard",
	Args:  cobra.ExactArgs(0),
	Run: func(cmd *cobra.Command, args []string) {

		address, err := cmd.Flags().GetString("address")
		if err != nil {
			log.Fatal(err)
		}

		if _, err := proc.StartBackground("dashboard"); err != nil {
			log.Fatalf("Error starting admin dashboard: %v\n", err)
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := utils.WriteToSocket(sctx, "/var/lib/ctrz/dashboard.sock", spec.DashboardServer{Address: address}); err != nil {
			log.Fatal(err)
		}

		fmt.Printf("Started dashboard\n")
	},
}

func init() {
	dashboardCmd.AddCommand(startDashboardCmd)
	startDashboardCmd.Flags().StringP("address", "a", "127.0.0.1:8080", "Specifies the TCP address to listen on, in the form 'host:port'")
}
