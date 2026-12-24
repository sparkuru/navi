package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"navi/internal/app"
	"navi/internal/proto"
)

type portableConfig struct {
	Server string `json:"server"`
	Token  string `json:"token"`
	CA     string `json:"ca,omitempty"`
	Mode   string `json:"mode"`
}

func validEndpoint(server string) bool {
	u, err := url.Parse(server)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func portableCmd(args []string) (err error) {
	if len(args) > 1 {
		return errors.New("用法: navi [--tun | --no-tun]")
	}
	if runtime.GOOS == "windows" {
		defer func() {
			if err != nil {
				fmt.Fprintln(os.Stderr, "navi:", err, "\n按回车退出。")
				fmt.Scanln()
			}
		}()
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "navi.json"))
	if err != nil {
		return errors.New("请将 navi.json 放在程序旁边，或运行 navi help 查看命令")
	}
	var cfg portableConfig
	if json.Unmarshal(data, &cfg) != nil || !validEndpoint(cfg.Server) || cfg.Token == "" || (cfg.Mode != "" && cfg.Mode != "auto" && cfg.Mode != "mixed" && cfg.Mode != "tun") {
		return errors.New("navi.json 配置无效，请向管理员索取新文件")
	}
	if len(args) == 1 {
		if args[0] == "--tun" {
			cfg.Mode = "tun"
		} else {
			cfg.Mode = "mixed"
		}
	}
	tun := cfg.Mode == "tun"
	if app.IsRunning() {
		return errors.New("navi 已在运行，请先执行 navi stop")
	}
	var ca []byte
	if cfg.CA != "" {
		ca = []byte(cfg.CA)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	fmt.Println("正在连接…")
	return app.RunWithToken(ctx, app.TokenRunOptions{
		Server: cfg.Server, Token: cfg.Token, CAPEM: ca,
		ForceTUN: tun, ForceMixed: !tun, SystemProxy: !tun && cfg.Mode != "mixed",
		OnReady: func(i app.Info, rr *proto.RedeemResponse) {
			if i.Mode == app.ModeTUN {
				fmt.Println("已连接，TUN 模式已启动，无需设置应用代理。")
			} else {
				fmt.Printf("已连接，代理地址 127.0.0.1:%d\n", i.MixedPort)
				if runtime.GOOS != "windows" || cfg.Mode == "mixed" {
					fmt.Println("请在应用中设置上述 HTTP 或 SOCKS5 代理。")
				}
			}
			if !rr.ExpiresAt.IsZero() {
				fmt.Println("有效期至", rr.ExpiresAt.Local().Format("2006-01-02 15:04:05 MST"))
			}
			fmt.Println("保持窗口打开，按 Ctrl+C 断开。")
		},
	})
}
