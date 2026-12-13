//go:build freebsd || netbsd || openbsd || dragonfly || solaris || aix

package main

import "os"

var unixLogo = artwork{
	compact:  "    ████    \n   ██████   \n  ████████  \n   ██  ██   \n   ██  ██   ",
	gradient: []color{value, accent, purple},
}

func (s *system) unixIdentity() {
	s.osName = join(s.platform, " ", s.kernel) + " " + s.arch
	s.osColor = value
	s.model, s.modelID = s.platform+" system", s.arch
	s.wm = first(os.Getenv("XDG_CURRENT_DESKTOP"), os.Getenv("DESKTOP_SESSION"))
	s.theme = os.Getenv("GTK_THEME")
}
