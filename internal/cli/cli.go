package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"navi/internal/app"
	"navi/internal/assets"
	"navi/internal/credentials"
	"navi/internal/proto"
	"navi/internal/state"
)

var version = "dev"

func Run(args []string) error {
	if len(args) == 0 || args[0] == "--tun" || args[0] == "--no-tun" {
		return portableCmd(args)
	}
	if strings.HasPrefix(args[0], "http://") || strings.HasPrefix(args[0], "https://") {
		return tokenCmd(args[0], args[1:])
	}
	switch args[0] {
	case "serve":
		return serveCmd(args[1:])
	case "issue":
		return issueCmd(args[1:])
	case "list":
		return listCmd(args[1:])
	case "revoke":
		return revokeCmd(args[1:])
	case "login":
		return loginCmd(args[1:])
	case "logout":
		return logoutCmd(args[1:])
	case "__daemon":
		return daemonCmd(args[1:])
	case "run":
		return runCmd(args[1:])
	case "stop":
		return app.Stop()
	case "status":
		return app.Status(os.Stdout)
	case "cleanup":
		return app.Cleanup()
	case "version":
		fmt.Println("navi", version)
		return nil
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

type proxyFlags struct {
	tun           *bool
	noTun         *bool
	mixedPort     *int
	logLevel      *string
	keep          *bool
	noSystemProxy *bool
}

func addProxyFlags(fs *flag.FlagSet) *proxyFlags {
	return &proxyFlags{
		tun:           fs.Bool("tun", false, "force TUN mode (requires root)"),
		noTun:         fs.Bool("no-tun", false, "force mixed HTTP/SOCKS proxy mode"),
		mixedPort:     fs.Int("mixed-port", 0, "mixed proxy port (0 = random free port)"),
		logLevel:      fs.String("log-level", "", "override mihomo log level"),
		keep:          fs.Bool("keep", false, "retain runtime files and logs after exit"),
		noSystemProxy: fs.Bool("no-system-proxy", false, "do not change the OS proxy in mixed mode"),
	}
}

func (f *proxyFlags) validate() error {
	if *f.tun && *f.noTun {
		return errors.New("--tun and --no-tun are mutually exclusive")
	}
	if *f.mixedPort < 0 || *f.mixedPort > 65535 {
		return fmt.Errorf("invalid --mixed-port %d", *f.mixedPort)
	}
	return nil
}

func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	profile := fs.String("profile", "", "mihomo profile path or URL (default: built-in DIRECT profile)")
	pf := addProxyFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := pf.validate(); err != nil {
		return err
	}

	profileData, profileName, err := loadProfile(*profile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return app.Run(ctx, app.RunOptions{
		Profile:     profileData,
		ProfileName: profileName,
		ForceTUN:    *pf.tun,
		ForceMixed:  *pf.noTun,
		MixedPort:   *pf.mixedPort,
		LogLevel:    *pf.logLevel,
		Keep:        *pf.keep,
		SystemProxy: !*pf.noSystemProxy,
		OnReady: func(info app.Info) {
			fmt.Printf("navi: running (mode=%s)\n", info.Mode)
			fmt.Printf("  controller: http://%s\n", info.Controller)
			fmt.Printf("  work dir:   %s\n", info.RunDir)
			fmt.Printf("  log:        %s\n", info.LogPath)
			printExports(info)
			fmt.Println("\nPress Ctrl+C to stop.")
		},
	})
}

func tokenCmd(server string, args []string) error {
	fs := flag.NewFlagSet("token", flag.ContinueOnError)
	pf := addProxyFlags(fs)
	ca := fs.String("ca", "", "extra CA certificate file (PEM)")
	flags, positional := splitArgs(args, map[string]bool{"mixed-port": true, "log-level": true, "ca": true})
	if err := fs.Parse(flags); err != nil {
		return err
	}
	if len(positional) < 1 {
		return errors.New("missing token")
	}
	if len(positional) > 1 {
		return fmt.Errorf("unexpected argument %q", positional[1])
	}
	if err := pf.validate(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return app.RunWithToken(ctx, app.TokenRunOptions{
		Server:      server,
		Token:       positional[0],
		CAFile:      *ca,
		ForceTUN:    *pf.tun,
		ForceMixed:  *pf.noTun,
		MixedPort:   *pf.mixedPort,
		LogLevel:    *pf.logLevel,
		Keep:        *pf.keep,
		SystemProxy: !*pf.noSystemProxy,
		OnReady: func(info app.Info, rr *proto.RedeemResponse) {
			printRunning(server, info, rr)
		},
	})
}

type loginSource struct {
	Server   string
	Token    string
	SavePath string
}

type daemonRequest struct {
	Server        string `json:"server"`
	Token         string `json:"token"`
	CAFile        string `json:"ca_file,omitempty"`
	ForceTUN      bool   `json:"force_tun,omitempty"`
	ForceMixed    bool   `json:"force_mixed,omitempty"`
	MixedPort     int    `json:"mixed_port,omitempty"`
	LogLevel      string `json:"log_level,omitempty"`
	Keep          bool   `json:"keep,omitempty"`
	NoSystemProxy bool   `json:"no_system_proxy,omitempty"`
	SavePath      string `json:"save_path,omitempty"`
	NoSave        bool   `json:"no_save,omitempty"`
}

func loginCmd(args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	pf := addProxyFlags(fs)
	ca := fs.String("ca", "", "extra CA certificate file (PEM)")
	noSave := fs.Bool("no-save", false, "leave saved credentials unchanged; runtime files removed on exit unless --keep")
	foreground := fs.Bool("foreground", false, "stay attached to the terminal")
	flags, positional := splitArgs(args, map[string]bool{"mixed-port": true, "log-level": true, "ca": true})
	if err := fs.Parse(flags); err != nil {
		return err
	}
	if err := pf.validate(); err != nil {
		return err
	}
	src, err := resolveLogin(positional)
	if err != nil {
		return err
	}
	if *foreground {
		return runLoginForeground(src, pf, *ca, *noSave)
	}
	return runLoginBackground(src, pf, *ca, *noSave)
}

func runLoginForeground(src loginSource, pf *proxyFlags, ca string, noSave bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return app.RunWithToken(ctx, app.TokenRunOptions{
		Server:      src.Server,
		Token:       src.Token,
		CAFile:      ca,
		ForceTUN:    *pf.tun,
		ForceMixed:  *pf.noTun,
		MixedPort:   *pf.mixedPort,
		LogLevel:    *pf.logLevel,
		Keep:        *pf.keep,
		SystemProxy: !*pf.noSystemProxy,
		OnReady: func(info app.Info, rr *proto.RedeemResponse) {
			printRunning(src.Server, info, rr)
			if src.SavePath != "" && !noSave {
				if err := saveCredentials(src.SavePath, src.Server, src.Token); err != nil {
					fmt.Fprintf(os.Stderr, "navi: cannot save credentials: %v\n", err)
				} else {
					fmt.Fprintf(os.Stderr, "navi: credentials saved to %s\n", src.SavePath)
				}
			}
		},
	})
}

// runLoginBackground starts a detached __daemon process, hands it the token
// over stdin (never argv or disk), and waits until it reports ready.
func runLoginBackground(src loginSource, pf *proxyFlags, ca string, noSave bool) error {
	if app.IsRunning() {
		return errors.New("navi is already running; run `navi stop` first")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	payload, err := json.Marshal(daemonRequest{
		Server:        src.Server,
		Token:         src.Token,
		CAFile:        ca,
		ForceTUN:      *pf.tun,
		ForceMixed:    *pf.noTun,
		MixedPort:     *pf.mixedPort,
		LogLevel:      *pf.logLevel,
		Keep:          *pf.keep,
		NoSystemProxy: *pf.noSystemProxy,
		SavePath:      src.SavePath,
		NoSave:        noSave,
	})
	if err != nil {
		return err
	}

	cmd := exec.Command(self, "__daemon")
	if *pf.keep {
		base := state.BaseDir()
		if err := os.MkdirAll(base, 0o700); err != nil {
			return err
		}
		logFile, err := os.OpenFile(filepath.Join(base, "daemon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		defer logFile.Close()
		cmd.Stderr = logFile
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer stdout.Close()
	cmd.SysProcAttr = daemonSysProcAttr()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if _, err := stdin.Write(payload); err != nil {
		_ = cmd.Process.Kill()
		return err
	}
	_ = stdin.Close()

	pid := cmd.Process.Pid
	defer cmd.Process.Release()
	started := make(chan daemonResult, 1)
	go func() {
		var result daemonResult
		if err := json.NewDecoder(stdout).Decode(&result); err != nil {
			result.Error = err.Error()
		}
		started <- result
	}()
	select {
	case result := <-started:
		if result.Error != "" {
			return fmt.Errorf("background login failed: %s", result.Error)
		}
		if result.Warning != "" {
			fmt.Fprintln(os.Stderr, result.Warning)
		}
	case <-time.After(30 * time.Second):
		return errors.New("background login did not become ready within 30s")
	}

	st, err := state.Load()
	if err != nil {
		return err
	}
	fmt.Printf("navi: running in background (pid %d)\n", pid)
	fmt.Printf("  server:     %s\n", src.Server)
	fmt.Printf("  mode:       %s\n", st.Mode)
	if !st.ExpiresAt.IsZero() {
		fmt.Printf("  expires:    %s\n", st.ExpiresAt.Local().Format(time.RFC3339))
	}
	if st.MixedPort > 0 {
		fmt.Printf("\n  export http_proxy=http://127.0.0.1:%d\n", st.MixedPort)
		fmt.Printf("  export https_proxy=http://127.0.0.1:%d\n", st.MixedPort)
		fmt.Printf("  export all_proxy=socks5://127.0.0.1:%d\n", st.MixedPort)
	}
	fmt.Printf("\n  controller: http://%s\n", st.Controller)
	fmt.Printf("  work dir:   %s\n", st.RunDir)
	fmt.Printf("  log:        %s\n", st.LogPath)
	fmt.Println("\n  stop with: navi stop")
	return nil
}

// Send startup diagnostics directly to the launcher without persistent files.
type daemonResult struct {
	Error   string
	Warning string
}

// daemonCmd is the detached side of `login`. It reads one JSON request from
// stdin and owns the session until a lease/expiry/stop ends it.
func daemonCmd(_ []string) (err error) {
	ready := false
	defer func() {
		if !ready && err != nil {
			_ = json.NewEncoder(os.Stdout).Encode(daemonResult{Error: err.Error()})
		}
	}()
	var req daemonRequest
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return fmt.Errorf("read daemon request: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return app.RunWithToken(ctx, app.TokenRunOptions{
		Server:      req.Server,
		Token:       req.Token,
		CAFile:      req.CAFile,
		ForceTUN:    req.ForceTUN,
		ForceMixed:  req.ForceMixed,
		MixedPort:   req.MixedPort,
		LogLevel:    req.LogLevel,
		Keep:        req.Keep,
		SystemProxy: !req.NoSystemProxy,
		OnReady: func(app.Info, *proto.RedeemResponse) {
			var result daemonResult
			if req.SavePath != "" && !req.NoSave {
				if err := saveCredentials(req.SavePath, req.Server, req.Token); err != nil {
					result.Warning = fmt.Sprintf("navi: cannot save credentials: %v", err)
				}
			}
			ready = true
			if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
				stop()
			}
		},
	})
}

func saveCredentials(path, server, token string) error {
	f, err := credentials.LoadOrEmpty(path)
	if err != nil {
		return err
	}
	f.Set(credentials.DefaultProfile, credentials.Profile{
		Server:  server,
		Token:   token,
		SavedAt: time.Now(),
	})
	return credentials.Save(path, f)
}

// resolveLogin picks credentials from positional args, environment, or the
// default credentials file, in that order.
func resolveLogin(args []string) (loginSource, error) {
	envServer, envToken := os.Getenv("NAVI_SERVER"), os.Getenv("NAVI_TOKEN")
	var src loginSource
	switch len(args) {
	case 0:
		if envServer != "" || envToken != "" {
			if envServer == "" || envToken == "" {
				return loginSource{}, errors.New("set both NAVI_SERVER and NAVI_TOKEN")
			}
			path, err := credentials.DefaultPath()
			if err != nil {
				return loginSource{}, err
			}
			src = loginSource{Server: envServer, Token: envToken, SavePath: path}
			break
		}
		path, err := credentials.DefaultPath()
		if err != nil {
			return loginSource{}, err
		}
		f, err := credentials.Load(path)
		if errors.Is(err, os.ErrNotExist) {
			return loginSource{}, fmt.Errorf("no credentials: pass HOST TOKEN, set NAVI_SERVER and NAVI_TOKEN, or create %s", path)
		}
		if err != nil {
			return loginSource{}, err
		}
		p, ok := f.Get(credentials.DefaultProfile)
		if !ok {
			return loginSource{}, fmt.Errorf("no %q profile in %s", credentials.DefaultProfile, path)
		}
		src = loginSource{Server: p.Server, Token: p.Token}
	case 1:
		if strings.HasPrefix(args[0], "http://") || strings.HasPrefix(args[0], "https://") {
			return loginSource{}, errors.New("missing token")
		}
		f, err := credentials.Load(args[0])
		if err != nil {
			return loginSource{}, err
		}
		p, ok := f.Get(credentials.DefaultProfile)
		if !ok {
			return loginSource{}, fmt.Errorf("no %q profile in %s", credentials.DefaultProfile, args[0])
		}
		src = loginSource{Server: p.Server, Token: p.Token}
	case 2:
		path, err := credentials.DefaultPath()
		if err != nil {
			return loginSource{}, err
		}
		src = loginSource{Server: args[0], Token: args[1], SavePath: path}
	default:
		return loginSource{}, errors.New("usage: navi login [HOST TOKEN | CREDENTIAL_FILE]")
	}

	if !strings.HasPrefix(src.Server, "http://") && !strings.HasPrefix(src.Server, "https://") {
		return loginSource{}, fmt.Errorf("invalid server %q: need http or https", src.Server)
	}
	if src.Token == "" {
		return loginSource{}, errors.New("empty token")
	}
	return src, nil
}

func logoutCmd(args []string) error {
	fs := flag.NewFlagSet("logout", flag.ContinueOnError)
	credFile := fs.String("credential", "", "credentials file (default: ~/.config/navi/credentials.json)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if app.IsRunning() {
		if err := app.Stop(); err != nil {
			return err
		}
	}
	path := *credFile
	if path == "" {
		var err error
		path, err = credentials.DefaultPath()
		if err != nil {
			return err
		}
	}
	f, err := credentials.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("navi: no saved credentials")
		return nil
	}
	if err != nil {
		return err
	}
	if !f.Remove(credentials.DefaultProfile) {
		fmt.Println("navi: no saved credentials")
		return nil
	}
	if len(f.Profiles) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if *credFile == "" {
			_ = os.Remove(filepath.Dir(path))
		}
	} else if err := credentials.Save(path, f); err != nil {
		return err
	}
	fmt.Println("navi: logged out")
	return nil
}

func printRunning(server string, info app.Info, rr *proto.RedeemResponse) {
	fmt.Printf("navi: running (mode=%s)\n", info.Mode)
	if server != "" {
		fmt.Printf("  server:     %s\n", server)
	}
	fmt.Printf("  expires:    %s\n", rr.ExpiresAt.Local().Format(time.RFC3339))
	fmt.Printf("  controller: http://%s\n", info.Controller)
	fmt.Printf("  work dir:   %s\n", info.RunDir)
	fmt.Printf("  log:        %s\n", info.LogPath)
	printExports(info)
	fmt.Println("\nPress Ctrl+C to stop.")
}

func printExports(info app.Info) {
	if info.MixedPort == 0 {
		return
	}
	fmt.Printf("\n  export http_proxy=http://127.0.0.1:%d\n", info.MixedPort)
	fmt.Printf("  export https_proxy=http://127.0.0.1:%d\n", info.MixedPort)
	fmt.Printf("  export all_proxy=socks5://127.0.0.1:%d\n", info.MixedPort)
}

// splitArgs separates flags from positional arguments so flags may appear
// before or after the token. valueFlags lists flags that consume a value.
func splitArgs(args []string, valueFlags map[string]bool) (flags, positional []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.ContainsRune(name, '=') {
				continue
			}
			if valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return flags, positional
}

func loadProfile(location string) ([]byte, string, error) {
	if location == "" {
		return assets.DefaultProfile, "builtin", nil
	}
	if strings.HasPrefix(location, "http://") || strings.HasPrefix(location, "https://") {
		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Get(location)
		if err != nil {
			return nil, "", fmt.Errorf("fetch profile: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, "", fmt.Errorf("fetch profile: %s", resp.Status)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			return nil, "", fmt.Errorf("fetch profile: %w", err)
		}
		return data, location, nil
	}
	data, err := os.ReadFile(location)
	if err != nil {
		return nil, "", err
	}
	return data, location, nil
}

func usage() {
	fmt.Fprint(os.Stderr, `navi - mihomo client and control server

Usage:
  navi [--tun | --no-tun]  connect using adjacent navi.json (foreground)
                      override auto/mixed/tun for this session; TUN needs root/admin
  navi login [HOST TOKEN | CREDENTIAL_FILE] [flags]
                      log in and start in the background (sources: args,
                      NAVI_SERVER/NAVI_TOKEN, or ~/.config/navi/credentials.json)
  navi logout        stop the session and remove saved credentials
  navi <server-url> <token> [flags]
                      one-shot login without saving credentials
  navi run [flags]   start mihomo with a local profile
  navi stop          stop the running instance
  navi status        show session and login info
  navi cleanup       stop and remove leftover runtime files
  navi version       print version

Login/token flags:
  --tun                force TUN mode (requires root)
  --no-tun             force mixed HTTP/SOCKS proxy mode
  --mixed-port PORT    mixed proxy port (0 = random)
  --log-level LEVEL    override mihomo log level
  --keep               retain runtime files and logs after exit
  --ca PATH            extra CA certificate (PEM) for the control server
  --no-system-proxy    do not change the OS proxy in mixed mode
  --no-save            (login) leave saved credentials unchanged; runtime files removed on exit unless --keep
  --foreground         (login) stay attached to the terminal

Run flags:
  --profile PATH|URL   mihomo profile (default: built-in DIRECT profile)
  --tun                force TUN mode (requires root)
  --no-tun             force mixed HTTP/SOCKS proxy mode
  --mixed-port PORT    mixed proxy port (0 = random)
  --log-level LEVEL    override mihomo log level
  --keep               retain runtime files and logs after exit
Control server and token management:
  navi serve [flags]        run the control server
  navi issue [flags] [--output navi.json [--tun]]  issue a token or export a portable configuration
  navi list [flags]         list tokens
  navi revoke [flags] <id>  revoke a token

Admin flags:
  --server URL         control server base URL (default http://127.0.0.1:9443)
  --admin-token TOKEN  admin bearer token (or NAVI_ADMIN_TOKEN)
  --ca PATH            extra CA certificate (PEM)

Serve flags:
  --listen ADDR        listen address (default 0.0.0.0:9443)
  --data DIR           data directory (default ./navi-data)
  --relay-host HOST    public host/IP for relay endpoints (required)
  --relay-ports RANGE  relay port range (default 9440-9480)
  --relay-profile FILE mihomo profile for relays (proxies/rules)
  --lease-interval D   client lease interval (default 60s)
  --session-grace D    lease-less session lifetime (default 3m)
  --tls-cert/--tls-key serve HTTPS
  --core PATH          mihomo core path (default: embedded)
`)
}
