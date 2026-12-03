package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	ansiReset       = "\x1b[0m"
	ansiBold        = "\x1b[1m"
	ansiCyan        = "\x1b[38;2;0;229;255m"   // #00e5ff (logo cyan nodes & pulse)
	ansiIndigo      = "\x1b[38;2;99;102;241m"  // #6366f1 (logo indigo nodes & ring)
	ansiLightIndigo = "\x1b[38;2;129;140;248m" // #818cf8 (logo edge highlights & keys)
	ansiGreen       = "\x1b[38;2;74;222;128m"  // INFO level
	ansiYellow      = "\x1b[38;2;250;204;21m"  // WARN level
	ansiRed         = "\x1b[38;2;248;113;113m" // ERROR level & error attrs
	ansiGray        = "\x1b[38;2;148;163;184m" // timestamps, DEBUG, punctuation
	ansiWhite       = "\x1b[38;2;241;245;249m" // standard messages & version
)

const bannerArt = `    +++             ##*
  +++++++         ######*
 ++++++++++     ##########
 ++++++++++*##############
  +++++++++*############*
    +++++*+  +  *######
     #***  +++++  ###*
     #***  +++++  ###*
    +++++*+  +  *######
  +++++++++*############*
 ++++++++++*##############
 ++++++++++     ##########
  +++++++         #######
    +++             ###`

// isColorEnabled reports whether ANSI color escape sequences should be emitted to w.
func isColorEnabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	if fc := os.Getenv("FORCE_COLOR"); fc != "" && fc != "0" {
		return true
	}
	return supportsANSI(f)
}

// formatBanner renders the ExoDeck startup banner with optional ANSI true-color styling.
func formatBanner(version string, useColor bool) string {
	if !useColor {
		return "\n" + bannerArt + "\n\n  ExoDeck - Version " + version + "\n  \n"
	}

	var b strings.Builder
	b.WriteByte('\n')

	activeColor := ""
	for _, r := range bannerArt {
		var nextColor string
		switch r {
		case '+':
			nextColor = ansiCyan
		case '#':
			nextColor = ansiIndigo
		case '*':
			nextColor = ansiLightIndigo
		default:
			nextColor = ""
		}

		if nextColor != activeColor {
			if nextColor == "" {
				b.WriteString(ansiReset)
			} else {
				b.WriteString(nextColor)
			}
			activeColor = nextColor
		}
		b.WriteRune(r)
	}
	if activeColor != "" {
		b.WriteString(ansiReset)
	}

	b.WriteString("\n\n  ")
	b.WriteString(ansiBold)
	b.WriteString(ansiCyan)
	b.WriteString("ExoDeck")
	b.WriteString(ansiReset)
	b.WriteString(ansiGray)
	b.WriteString(" - ")
	b.WriteString(ansiLightIndigo)
	b.WriteString("Version ")
	b.WriteString(ansiBold)
	b.WriteString(ansiWhite)
	b.WriteString(version)
	b.WriteString(ansiReset)
	b.WriteString("\n  \n")

	return b.String()
}

func printBannerTo(w io.Writer, version string, useColor bool) {
	_, _ = io.WriteString(w, formatBanner(version, useColor))
}

type groupedAttr struct {
	prefix string
	attr   slog.Attr
}

// colorConsoleHandler is a lightweight slog.Handler that writes ANSI-colored log lines.
type colorConsoleHandler struct {
	w      io.Writer
	mu     *sync.Mutex
	level  slog.Leveler
	attrs  []groupedAttr
	groups []string
}

func newColorConsoleHandler(w io.Writer, level slog.Leveler) *colorConsoleHandler {
	return &colorConsoleHandler{
		w:     w,
		mu:    &sync.Mutex{},
		level: level,
	}
}

func (h *colorConsoleHandler) Enabled(_ context.Context, l slog.Level) bool {
	minLevel := slog.LevelInfo
	if h.level != nil {
		minLevel = h.level.Level()
	}
	return l >= minLevel
}

func (h *colorConsoleHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder

	if !r.Time.IsZero() {
		b.WriteString(ansiGray)
		b.WriteString(r.Time.Format("15:04:05"))
		b.WriteString(ansiReset)
		b.WriteByte(' ')
	}

	levelLabel, levelColor := formatLogLevel(r.Level)
	b.WriteString(levelColor)
	b.WriteString(levelLabel)
	b.WriteString(ansiReset)
	b.WriteByte(' ')

	msgColor := ansiWhite
	switch {
	case r.Level >= slog.LevelError:
		msgColor = ansiRed
	case r.Level >= slog.LevelWarn:
		msgColor = ansiYellow
	}
	b.WriteString(msgColor)
	b.WriteString(r.Message)
	b.WriteString(ansiReset)

	for _, ga := range h.attrs {
		appendColoredAttr(&b, ga.prefix, ga.attr)
	}

	recordPrefix := strings.Join(h.groups, ".")
	r.Attrs(func(a slog.Attr) bool {
		appendColoredAttr(&b, recordPrefix, a)
		return true
	})

	b.WriteByte('\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *colorConsoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	clone := h.clone()
	prefix := strings.Join(h.groups, ".")
	for _, a := range attrs {
		clone.attrs = append(clone.attrs, groupedAttr{
			prefix: prefix,
			attr:   a,
		})
	}
	return clone
}

func (h *colorConsoleHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	clone := h.clone()
	clone.groups = append(clone.groups, name)
	return clone
}

func (h *colorConsoleHandler) clone() *colorConsoleHandler {
	return &colorConsoleHandler{
		w:      h.w,
		mu:     h.mu,
		level:  h.level,
		attrs:  slices.Clone(h.attrs),
		groups: slices.Clone(h.groups),
	}
}

func formatLogLevel(l slog.Level) (string, string) {
	switch {
	case l < slog.LevelInfo:
		return "DEBUG", ansiGray
	case l < slog.LevelWarn:
		return "INFO ", ansiBold + ansiGreen
	case l < slog.LevelError:
		return "WARN ", ansiBold + ansiYellow
	default:
		return "ERROR", ansiBold + ansiRed
	}
}

func appendColoredAttr(b *strings.Builder, prefix string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}

	if a.Value.Kind() == slog.KindGroup {
		groupAttrs := a.Value.Group()
		if len(groupAttrs) == 0 {
			return
		}
		nextPrefix := prefix
		if a.Key != "" {
			if nextPrefix != "" {
				nextPrefix += "." + a.Key
			} else {
				nextPrefix = a.Key
			}
		}
		for _, sub := range groupAttrs {
			appendColoredAttr(b, nextPrefix, sub)
		}
		return
	}

	key := a.Key
	if prefix != "" {
		if key != "" {
			key = prefix + "." + key
		} else {
			key = prefix
		}
	}

	rawVal := formatAttrValue(a.Value)
	valStr := rawVal
	if needsQuoting(rawVal) {
		valStr = strconv.Quote(rawVal)
	}

	b.WriteByte(' ')
	b.WriteString(ansiLightIndigo)
	b.WriteString(key)
	b.WriteString(ansiGray)
	b.WriteByte('=')

	switch {
	case strings.EqualFold(a.Key, "url") || strings.HasPrefix(rawVal, "http://") || strings.HasPrefix(rawVal, "https://"):
		b.WriteString(ansiCyan)
		b.WriteString(valStr)
		b.WriteString(ansiReset)
	case strings.EqualFold(a.Key, "err") || strings.EqualFold(a.Key, "error"):
		b.WriteString(ansiRed)
		b.WriteString(valStr)
		b.WriteString(ansiReset)
	default:
		b.WriteString(ansiReset)
		b.WriteString(valStr)
	}
}

func formatAttrValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindString:
		return v.String()
	case slog.KindTime:
		return v.Time().Format("2006-01-02T15:04:05Z07:00")
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindInt64:
		return strconv.FormatInt(v.Int64(), 10)
	case slog.KindUint64:
		return strconv.FormatUint(v.Uint64(), 10)
	case slog.KindFloat64:
		return strconv.FormatFloat(v.Float64(), 'g', -1, 64)
	case slog.KindBool:
		return strconv.FormatBool(v.Bool())
	case slog.KindAny:
		return fmt.Sprint(v.Any())
	default:
		return v.String()
	}
}

func needsQuoting(s string) bool {
	if s == "" {
		return true
	}
	return strings.ContainsAny(s, " \t\r\n\"=")
}

// multiHandler fans out log records to multiple slog.Handlers.
type multiHandler struct {
	handlers []slog.Handler
}

func newMultiHandler(handlers ...slog.Handler) *multiHandler {
	return &multiHandler{handlers: slices.Clone(handlers)}
}

func (m *multiHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, h := range m.handlers {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r.Clone()); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: next}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: next}
}
