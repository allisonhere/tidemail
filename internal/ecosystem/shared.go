package ecosystem

import (
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/config"
)

// ApplySharedTheme applies the shared theme preference to cfg in memory. The
// precedence is the protocol's: TideMail's own theme setting if the user chose
// one, else the shared preference, else TideMail's default. TideMail cannot
// tell "chose the default" from "never chose", so a theme equal to the
// built-in default counts as not chosen. known reports whether a theme name
// exists; an unknown shared theme is ignored. The configuration file is never
// rewritten here. It returns the source of the theme now in effect.
func ApplySharedTheme(cfg *config.Config, sh svc.Shared, known func(string) bool) (source string) {
	def := config.DefaultConfig().Theme
	if sh.Theme != "" && known != nil && !known(sh.Theme) {
		sh.Theme = ""
	}
	value, source := svc.Resolve(cfg.Theme, cfg.Theme != def, sh.Theme, def)
	cfg.Theme = value
	return source
}
