package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/api"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/config"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/ingest"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/store"
	"github.com/jiaozhenwu/ai-agents-prompt/web"
)

const (
	// serviceVersion 标识第一里程碑 API 与服务版本。
	serviceVersion = "0.1.0-m1"
	// shutdownTimeout 限制进程收到退出信号后的优雅停机等待时长。
	shutdownTimeout = 5 * time.Second
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("[FATAL] 配置加载失败: %v", err)
	}

	st, err := store.NewJSONStore(cfg.DataFile)
	if err != nil {
		log.Fatalf("[FATAL] 初始化本地存储失败: %v", err)
	}

	fetcher := ingest.NewHTTPClientGitHubFetcher(cfg.GitHubAPIBaseURL, cfg.GitHubRawBaseURL, cfg.GitHubToken)
	ingestSvc := ingest.NewService(fetcher, st)
	srv := api.NewServer(st, ingestSvc, cfg.CORSAllowedOrigins, web.Assets, serviceVersion)

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("[INFO] AI Skills & Prompts Hub 已启动，监听 %s（数据文件: %s）", cfg.Addr, cfg.DataFile)
		if serveErr := httpServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("[INFO] 收到信号 %s，开始优雅停机...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("[ERROR] 服务优雅停机失败: %v", err)
		}
	case serveErr := <-errCh:
		if serveErr != nil {
			log.Fatalf("[FATAL] HTTP 服务运行失败: %v", serveErr)
		}
	}
}
