package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/anytty/anytty/shared/transport/selfrelay"
	"github.com/spf13/cobra"
)

const relaySecretEnvVar = "ANYTTY_RELAY_SECRET"

func newRelayCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "relay",
		Short: "Run an open-source single-endpoint self-hosted UDP relay",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newRelayServeCommand())
	return cmd
}

func newRelayServeCommand() *cobra.Command {
	var (
		listenAddr       string
		signalListenAddr string
		publicIP         string
		secret           string
		tlsCert          string
		tlsKey           string
		insecureDev      bool
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start a single-endpoint self-hosted QUIC UDP relay and signaling server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			effectiveSecret := secret
			if effectiveSecret == "" {
				effectiveSecret = os.Getenv(relaySecretEnvVar)
			}
			if strings.TrimSpace(effectiveSecret) == "" && !insecureDev {
				return usageCLIError("self-hosted relay requires --secret or " + relaySecretEnvVar + " (pass --insecure-dev only for local testing)")
			}

			srv, err := selfrelay.Start(selfrelay.ServerConfig{
				ListenAddr:       listenAddr,
				SignalListenAddr: signalListenAddr,
				PublicIP:         publicIP,
				Secret:           effectiveSecret,
				AllowInsecureDev: insecureDev,
				TLSCertFile:      tlsCert,
				TLSKeyFile:       tlsKey,
			})
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(),
				"AnyTTY self-hosted relay listening:\n  UDP relay+STUN : %s\n  Signaling API  : %s\n  Relay endpoint : %s\n",
				srv.UDPAddr(), srv.SignalURL(), srv.RelayEndpoint(),
			)

			baseCtx := cmd.Context()
			if baseCtx == nil {
				baseCtx = context.Background()
			}
			ctx, stop := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
			defer stop()

			<-ctx.Done()

			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return srv.Close(shutdownCtx)
		},
	}

	cmd.Flags().StringVar(&listenAddr, "listen", selfrelay.DefaultListenAddr, "UDP listen address for QUIC relay and STUN responder")
	cmd.Flags().StringVar(&signalListenAddr, "signal-listen", selfrelay.DefaultSignalListenAddr, "TCP listen address for HTTP/JSON signaling API")
	cmd.Flags().StringVar(&publicIP, "public-ip", "", "literal public IP address advertised to peers")
	cmd.Flags().StringVar(&secret, "secret", "", "shared Bearer authentication secret (defaults to $"+relaySecretEnvVar+")")
	cmd.Flags().StringVar(&tlsCert, "tls-cert", "", "optional TLS certificate file for signaling HTTPS server")
	cmd.Flags().StringVar(&tlsKey, "tls-key", "", "optional TLS private key file for signaling HTTPS server")
	cmd.Flags().BoolVar(&insecureDev, "insecure-dev", false, "allow starting without --secret for local development only")
	return cmd
}
