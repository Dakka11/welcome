package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Package builds set this with -X main.version.
var version = "dev"

const usage = `Usage: welcome [options]

Print a terminal greeting and a snapshot of this machine.

  -c, --config FILE  Read FILE instead of WELCOME_CONFIG or the default files
  -b, --banner TEXT  Override the banner for this run
  -o, --offline      Skip public lookups and cached results (local IPs remain)
      --online       Enable public lookups for this run even if disabled in config
      --no-cache     Bypass the public lookup cache (do not read or write cache)
  -w, --width N      Override terminal width in columns (positive integer)
      --no-color     Disable ANSI colors
      --no-clear     Preserve the screen and scrollback
  -h, --help         Show this help and exit
  -v, --version      Show the version and exit

Use --option=value for values beginning with a dash.
Example: welcome --offline --no-clear --banner "Hello"
`

type options struct {
	configPath, banner                 string
	width                              int
	offline, online, noCache           bool
	noColor, noClear, help, version    bool
}

func parseOptions(args []string) (options, error) {
	var opts options
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		name, value, inline := strings.Cut(arg, "=")
		// Never consume a following switch (especially --offline) as text.
		takeValue := func() string {
			if !inline && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
				value, args = args[0], args[1:]
			}
			return value
		}
		switch name {
		case "-c", "--config":
			opts.configPath = takeValue()
			if !printable(opts.configPath) {
				return options{}, fmt.Errorf("%s requires a file path", name)
			}
		case "-b", "--banner":
			opts.banner = takeValue()
			if !validBanner(opts.banner) {
				return options{}, fmt.Errorf("%s requires nonblank single-line text", name)
			}
		case "-w", "--width":
			width, err := strconv.Atoi(takeValue())
			if err != nil || width <= 0 {
				return options{}, fmt.Errorf("%s requires a positive integer", name)
			}
			opts.width = width
		default:
			switch arg {
			case "-h", "--help":
				opts.help = true
			case "-v", "--version":
				opts.version = true
			case "-o", "--offline":
				opts.offline, opts.online = true, false
			case "--online":
				opts.online, opts.offline = true, false
			case "--no-cache":
				opts.noCache = true
			case "--no-color":
				opts.noColor = true
			case "--no-clear":
				opts.noClear = true
			case "--":
				if len(args) > 0 {
					return options{}, fmt.Errorf("unexpected argument %q", args[0])
				}
			default:
				return options{}, fmt.Errorf("unexpected argument %q", arg)
			}
		}
	}
	return opts, nil
}
