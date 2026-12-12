//go:build freebsd || netbsd || openbsd || dragonfly || solaris || aix

package main

import "os"

func (s *system) unixIdentity() {
	s.osName = join(s.platform, " ", s.kernel) + " " + s.arch
	s.osColor = value
	s.art = "    ████    \n   ██████   \n  ████████  \n   ██  ██   \n   ██  ██   "
	s.gradient = []color{value, accent, purple}
	s.model, s.modelID = s.platform+" system", s.arch
	s.wm = first(os.Getenv("XDG_CURRENT_DESKTOP"), os.Getenv("DESKTOP_SESSION"))
	s.theme = os.Getenv("GTK_THEME")
}
