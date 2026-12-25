package engine

import (
	"regexp"
	"strings"
	"time"
)

var notifyVariablePattern = regexp.MustCompile(`\{\{\s*(\$[^{}\s]+)\s*\}\}`)

func renderNotifyTemplate(template string, variables VariableManager, now time.Time) string {
	return notifyVariablePattern.ReplaceAllStringFunc(template, func(match string) string {
		key := strings.TrimSpace(match[2 : len(match)-2])[1:]
		if key == "now" {
			return now.Format(time.RFC3339)
		}
		if state, ok := variables.Get(key); ok {
			return state.ValueString()
		}
		if scope, name, ok := strings.Cut(key, "."); ok {
			if state, found := variables.GetScoped(scope, name); found {
				return state.ValueString()
			}
		}
		return match
	})
}
