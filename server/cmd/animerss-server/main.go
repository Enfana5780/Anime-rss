package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Enfana5780/anime-rss/internal/api"
	"github.com/Enfana5780/anime-rss/internal/service"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func main() {
	dataDir := os.Getenv("TRIM_PKGVAR")
	appDest := os.Getenv("TRIM_APPDEST")
	dev := os.Getenv("ANIMERSS_DEV") == "1" || dataDir == ""
	if dataDir == "" {
		dataDir = filepath.Join(".", "data")
	}
	if appDest == "" {
		appDest = filepath.Join(".", "app")
	}
	webDir := os.Getenv("ANIMERSS_WEB")
	if webDir == "" {
		webDir = filepath.Join(appDest, "www")
	}
	binDir := os.Getenv("ANIMERSS_BIN")
	if binDir == "" {
		binDir = filepath.Join(appDest, "bin")
		if dev && os.Getenv("TRIM_APPDEST") == "" {
			if st, err := os.Stat(filepath.Join("..", "package", "app", "bin")); err == nil && st.IsDir() {
				binDir = filepath.Join("..", "package", "app", "bin")
			}
		}
	}
	logDir := filepath.Join(dataDir, "logs")
	log, err := util.NewLogger(logDir, "info")
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化日志失败: %v\n", err)
		os.Exit(1)
	}
	defer log.Close()
	app, err := service.New(service.Config{
		DataDir: dataDir, CoverDir: filepath.Join(dataDir, "covers"), LogDir: logDir, BinDir: binDir, WebDir: webDir, Dev: dev,
	}, log)
	if err != nil {
		log.Errorf("初始化服务失败: %v", err)
		os.Exit(1)
	}
	defer app.Close()
	app.StartBackground()
	srv := api.New(app, log, webDir, dev)
	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	var listeners []net.Listener
	var addresses []string
	socketPath := os.Getenv("ANIMERSS_SOCKET")
	if socketPath == "" && os.Getenv("TRIM_APPDEST") != "" {
		socketPath = filepath.Join(appDest, "app.sock")
	}
	if socketPath != "" {
		_ = os.Remove(socketPath)
		if err := os.MkdirAll(filepath.Dir(socketPath), 0o755); err != nil {
			log.Errorf("创建 socket 目录失败: %v", err)
			os.Exit(1)
		}
		l, err := net.Listen("unix", socketPath)
		if err != nil {
			log.Errorf("监听 Unix socket 失败: %v", err)
			os.Exit(1)
		}
		_ = os.Chmod(socketPath, 0o660)
		listeners = append(listeners, l)
		addresses = append(addresses, "unix:"+socketPath)
	}
	tcpAddr := os.Getenv("ANIMERSS_LISTEN")
	if tcpAddr == "" && dev {
		tcpAddr = "127.0.0.1:7788"
	}
	if tcpAddr != "" {
		l, err := net.Listen("tcp", tcpAddr)
		if err != nil {
			log.Errorf("监听 TCP 失败: %v", err)
			os.Exit(1)
		}
		listeners = append(listeners, l)
		addresses = append(addresses, l.Addr().String())
	}
	if len(listeners) == 0 {
		log.Errorf("没有可用的监听地址")
		os.Exit(1)
	}
	for i := 1; i < len(listeners); i++ {
		go func(l net.Listener) {
			if err := httpServer.Serve(l); err != nil && err != http.ErrServerClosed {
				log.Errorf("HTTP 服务退出: %v", err)
			}
		}(listeners[i])
	}
	log.Infof("Anime RSS 番剧订阅启动: %s", strings.Join(addresses, ", "))
	go func() {
		if err := httpServer.Serve(listeners[0]); err != nil && err != http.ErrServerClosed {
			log.Errorf("HTTP 服务退出: %v", err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Infof("收到停止信号，正在退出")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	if socketPath != "" {
		_ = os.Remove(socketPath)
	}
}
