// Package i18n translates the user-facing messages MeowFlixEmby produces
// itself (status, tray menu, settings-page results). The Chinese text is the
// key: T returns it as-is for Chinese and looks up the English version
// otherwise, so a missing translation degrades to Chinese, never to nothing.
// Messages that wrap Go errors keep the error text as-is.
package i18n

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
)

const (
	ZH = "zh"
	EN = "en"
)

// Languages are the ui.language values; "auto" follows the system.
var Languages = []string{"auto", ZH, EN}

var current atomic.Value // string; process default (tray, message boxes)

// Normalize maps a ui.language value or a locale ("zh-CN", "en-US") to ZH or
// EN; "auto" and unknown values resolve to the system language.
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(l, "zh"):
		return ZH
	case strings.HasPrefix(l, "en"):
		return EN
	}
	return System()
}

// SetDefault sets the process language from ui.language.
func SetDefault(lang string) { current.Store(Normalize(lang)) }

// Default is the process language (system language until SetDefault).
func Default() string {
	if v, ok := current.Load().(string); ok && v != "" {
		return v
	}
	return System()
}

// T translates zh into lang and formats it with args (fmt verbs).
func T(lang, zh string, args ...any) string {
	s := zh
	if Normalize(lang) == EN {
		if en, ok := en[zh]; ok {
			s = en
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Msg is a message translated when it is shown, so a status set while the
// page was Chinese reads in English after switching.
type Msg struct {
	Format string
	Args   []any
}

// M builds a Msg.
func M(zh string, args ...any) Msg { return Msg{Format: zh, Args: args} }

// In renders m in lang ("" for an empty Msg). Msg arguments and errors made
// with Errorf are rendered in lang too.
func (m Msg) In(lang string) string {
	if m.Format == "" {
		return ""
	}
	args := make([]any, len(m.Args))
	for i, a := range m.Args {
		switch v := a.(type) {
		case Msg:
			args[i] = v.In(lang) // nested message
		case error:
			args[i] = ErrorIn(v, lang)
		default:
			args[i] = a
		}
	}
	return T(lang, m.Format, args...)
}

// Empty reports whether m has no text.
func (m Msg) Empty() bool { return m.Format == "" }

// Error is an error whose text is translated by the caller's language.
type Error struct{ Msg }

// Errorf builds a translatable error.
func Errorf(zh string, args ...any) error { return &Error{M(zh, args...)} }

func (e *Error) Error() string { return e.In(Default()) }

// ErrorIn renders err in lang when it is translatable, else its plain text.
func ErrorIn(err error, lang string) string {
	if err == nil {
		return ""
	}
	var e *Error
	if errors.As(err, &e) && e.Error() == err.Error() {
		return e.In(lang) // err is (or only wraps) a translatable error
	}
	return err.Error()
}
