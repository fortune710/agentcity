package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/auth"
	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

var (
	githubURL   string // empty means github.com; tests and demos point it elsewhere
	devicePause func(context.Context, time.Duration) error
)

// account is one command's view of a server and what is kept for it.
type account struct {
	api       *auth.Server
	store     *auth.TokenStore
	cfgPath   string
	requestID string
}

var errNoServer = errors.New("no server named: pass --host https://your-server")

// openAccount picks the server: --host, then AGENTCITY_SERVER, then the one
// last signed in to.
func openAccount(cmd *cobra.Command, host string) (*account, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	for _, next := range []string{os.Getenv("AGENTCITY_SERVER"), cfg.Server} {
		if host == "" {
			host = next
		}
	}
	if host == "" {
		return nil, errNoServer
	}
	if host, err = auth.NormalizeHost(host); err != nil {
		return nil, err
	}
	a := &account{store: auth.NewTokenStore(filepath.Dir(path)), cfgPath: path, requestID: auth.NewRequestID()}
	header := http.Header{}
	header.Set("X-Request-Id", a.requestID)
	header.Set("X-AgentCity-Version", version)
	header.Set("X-AgentCity-OS", runtime.GOOS)
	header.Set("X-AgentCity-OS-Version", logging.OSVersion())
	header.Set("X-AgentCity-Arch", runtime.GOARCH)
	header.Set("X-AgentCity-Command", commandName(cmd))
	a.api = &auth.Server{Host: host, Header: header}
	return a, nil
}

// event logs a step of signing in or out. It names no server, user or secret.
func (a *account) event(ctx context.Context, name string) {
	logging.FromContext(ctx).Info(name, zap.String("event", name), zap.String("request_id", a.requestID))
}

func (a *account) rememberServer() error {
	cfg, err := config.LoadFile(a.cfgPath)
	if err != nil {
		return err
	}
	cfg.Server = a.api.Host
	return config.Save(a.cfgPath, cfg)
}

func newLoginCmd(stdout io.Writer) *cobra.Command {
	var host string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign in to a sync server with GitHub",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := openAccount(cmd, host)
			if err != nil {
				return err
			}
			if err := a.login(cmd.Context(), stdout); err != nil {
				return fmt.Errorf("login: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "Address of the sync server")
	return cmd
}

func (a *account) login(ctx context.Context, stdout io.Writer) error {
	clientID, err := a.api.ClientID(ctx)
	if err != nil {
		return err
	}
	flow := &auth.DeviceFlow{ClientID: clientID, BaseURL: githubURL, Pause: devicePause}
	code, err := flow.Start(ctx)
	if err != nil {
		return err
	}
	a.event(ctx, "auth.device_flow_started")
	if _, err := fmt.Fprintf(stdout, "To sign in, open %s\nand enter the code %s\nWaiting for GitHub...\n",
		code.VerificationURI, code.UserCode); err != nil {
		return err
	}
	githubToken, err := flow.Wait(ctx, code)
	if err != nil {
		return err
	}
	session, err := a.api.Exchange(ctx, githubToken)
	if err != nil {
		return err
	}
	a.event(ctx, "auth.device_exchanged")
	previous, previousErr := a.store.Load(a.api.Host)
	where, err := a.store.Save(a.api.Host, session)
	if err != nil {
		return err
	}
	if previousErr == nil { // best effort: the replaced session should not linger
		_ = a.api.Logout(ctx, previous.Token)
	}
	if err := a.rememberServer(); err != nil {
		return err
	}
	if _, err = fmt.Fprintf(stdout, "Signed in to %s as %s. The session is kept in the %s.\n",
		a.api.Host, session.Username, where); err != nil {
		return err
	}
	return announceDaemonSync(stdout)
}

func newLogoutCmd(stdout io.Writer) *cobra.Command {
	var host string
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Sign this machine out of a sync server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := openAccount(cmd, host)
			if err != nil {
				return err
			}
			if err := a.logout(cmd.Context(), stdout); err != nil {
				return fmt.Errorf("logout: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "Address of the sync server")
	return cmd
}

// logout removes the session from this machine even when the server cannot be
// told, and says so.
func (a *account) logout(ctx context.Context, stdout io.Writer) error {
	session, err := a.store.Load(a.api.Host)
	if errors.Is(err, auth.ErrNoCredential) {
		_, err = fmt.Fprintf(stdout, "Not signed in to %s.\n", a.api.Host)
		return err
	}
	if err != nil {
		return err
	}
	revokeErr := a.api.Logout(ctx, session.Token)
	if err := a.store.Delete(a.api.Host); err != nil {
		return err
	}
	if revokeErr != nil && !errors.Is(revokeErr, auth.ErrUnauthorized) {
		logging.FromContext(ctx).Warn("auth.revoke_failed",
			zap.String("event", "auth.revoke_failed"), zap.String("request_id", a.requestID), zap.Error(revokeErr))
		_, err = fmt.Fprintf(stdout, "%s could not be reached, so the session stays valid there.\n"+
			"It has been removed from this machine.\n", a.api.Host)
		return err
	}
	a.event(ctx, "auth.token_revoked")
	_, err = fmt.Fprintf(stdout, "Signed out of %s.\n", a.api.Host)
	return err
}
