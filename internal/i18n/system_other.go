//go:build !windows

package i18n

import (
	"os"
	"strings"
)

// System derives the language from LC_ALL / LC_MESSAGES / LANG.
func System() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if strings.HasPrefix(strings.ToLower(v), "zh") {
				return ZH
			}
			return EN
		}
	}
	return EN
}
