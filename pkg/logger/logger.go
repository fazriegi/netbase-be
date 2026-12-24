package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/fazriegi/netbase-be/pkg"
	"gopkg.in/natefinch/lumberjack.v2"
)

func SetupLogger(filename string) io.WriteCloser {
	logRotator := &lumberjack.Logger{
		Filename:   filename,
		MaxSize:    10,
		MaxBackups: 5,
		MaxAge:     30,
		Compress:   true,
		LocalTime:  true,
	}

	multiWriter := io.MultiWriter(os.Stdout, logRotator)

	wd, _ := os.Getwd()

	baseHandler := slog.NewJSONHandler(multiWriter, &slog.HandlerOptions{
		AddSource: true,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.SourceKey {
				if src, ok := a.Value.Any().(*slog.Source); ok && src != nil {
					if wd != "" {
						if rel, err := filepath.Rel(wd, src.File); err == nil && !strings.HasPrefix(rel, "..") {
							src.File = filepath.ToSlash(rel)
							return a
						}
					}
					src.File = filepath.Base(src.File)
				}
			}
			return a
		},
	})

	slog.SetDefault(slog.New(&ContextHandler{Handler: baseHandler}))

	return logRotator
}

type ContextHandler struct {
	slog.Handler
}

func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if reqID, ok := pkg.RequestIDFromContext(ctx); ok && reqID != "" {
		r = r.Clone()
		r.AddAttrs(slog.String("request_id", reqID))
	}

	return h.Handler.Handle(ctx, r)
}

func (h *ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ContextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *ContextHandler) WithGroup(name string) slog.Handler {
	return &ContextHandler{Handler: h.Handler.WithGroup(name)}
}
