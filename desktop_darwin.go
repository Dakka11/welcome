package main

import (
	"fmt"
	"math"
	"runtime"
	"strconv"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The frameworks own Objective-C classes used until exit. Keep them loaded.
func framework(name string) uintptr {
	lib, _ := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_LOCAL)
	return lib
}

var (
	selString  = objc.RegisterName("stringWithUTF8String:")
	selUTF8    = objc.RegisterName("UTF8String")
	selKind    = objc.RegisterName("isKindOfClass:")
	selKey     = objc.RegisterName("objectForKey:")
	selIndex   = objc.RegisterName("objectAtIndex:")
	selCount   = objc.RegisterName("count")
	selRelease = objc.RegisterName("release")
)

func nsClass(name string) objc.ID  { return objc.ID(objc.GetClass(name)) }
func nsString(text string) objc.ID { return nsClass("NSString").Send(selString, text) }

func goString(text objc.ID) string {
	if text == 0 || !objc.Send[bool](text, selKind, nsClass("NSString")) {
		return ""
	}
	return objc.Send[string](text, selUTF8)
}

// Autoreleased objects must be drained on the thread that created them.
func withAutoreleasePool(work func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := nsClass("NSAutoreleasePool").Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	work()
}

func (s *system) macDesktop(jobs *queryGroup) {
	if framework("AppKit") == 0 {
		return
	}
	jobs.run(func() { withAutoreleasePool(s.macDevices) })
	withAutoreleasePool(func() {
		s.macDisplays()
		s.macPreferences()
	})
}

func (s *system) macDisplays() {
	cg := framework("CoreGraphics")
	if cg == 0 {
		return
	}
	type rect struct{ x, y, width, height float64 }
	modeFor := bind[func(uint32) uintptr](cg, "CGDisplayCopyDisplayMode")
	release := bind[func(uintptr)](cg, "CGDisplayModeRelease")
	width := bind[func(uintptr) int](cg, "CGDisplayModeGetPixelWidth")
	height := bind[func(uintptr) int](cg, "CGDisplayModeGetPixelHeight")
	refresh := bind[func(uintptr) float64](cg, "CGDisplayModeGetRefreshRate")
	bounds := bind[func(uint32) rect](cg, "CGDisplayBounds")
	main := bind[func(uint32) uint32](cg, "CGDisplayIsMain")
	screens := nsClass("NSScreen").Send(objc.RegisterName("screens"))
	number := nsString("NSScreenNumber")
	description := objc.RegisterName("deviceDescription")
	name := objc.RegisterName("localizedName")
	maxFPS := objc.RegisterName("maximumFramesPerSecond")
	responds := objc.RegisterName("respondsToSelector:")
	for i, n := 0, int(screens.Send(selCount)); i < n; i++ {
		screen := screens.Send(selIndex, i)
		id := uint32(screen.Send(description).Send(selKey, number).Send(objc.RegisterName("unsignedIntValue")))
		mode := modeFor(id)
		if mode == 0 {
			continue
		}
		w, h, hz := width(mode), height(mode), refresh(mode)
		release(mode)
		// The driver can report an unrotated mode for a portrait screen.
		frame := bounds(id)
		if (w > h) != (frame.width > frame.height) {
			w, h = h, w
		}
		if hz == 0 && objc.Send[bool](screen, responds, maxFPS) {
			hz = float64(screen.Send(maxFPS))
		}
		var label string
		if objc.Send[bool](screen, responds, name) {
			label = goString(screen.Send(name))
		}
		s.addDisplay(label, fmt.Sprintf("%dx%d", w, h), math.Round(hz), main(id) != 0)
	}
}

func (s *system) macPreferences() {
	process := nsClass("NSProcessInfo").Send(objc.RegisterName("processInfo"))
	const thermalSerious = 2
	if process.Send(objc.RegisterName("thermalState")) >= thermalSerious {
		s.thermal, s.thermalColor = "Attention required", warning
	} else {
		s.thermal, s.thermalColor = "Nominal", success
	}
	defaults := nsClass("NSUserDefaults").Send(objc.RegisterName("standardUserDefaults"))
	theme := "Aqua"
	if defaults.Send(objc.RegisterName("integerForKey:"), nsString("AppleAquaColorVariant")) == 6 {
		theme = "Graphite"
	}
	stringForKey := objc.RegisterName("stringForKey:")
	appearance := goString(defaults.Send(stringForKey, nsString("AppleInterfaceStyle")))
	s.theme = theme + " · " + first(appearance, "Light")
	font := goString(defaults.Send(stringForKey, nsString("NSFixedPitchFont")))
	s.font = "SF Pro · " + first(font, "Menlo")
	sky := nsClass("NSBundle").Send(objc.RegisterName("bundleWithPath:"), nsString("/System/Library/PrivateFrameworks/SkyLight.framework"))
	version := goString(sky.Send(objc.RegisterName("objectForInfoDictionaryKey:"), nsString("CFBundleShortVersionString")))
	s.wm = join("Quartz Compositor", " ", version)
	if s.terminal != "terminal" && s.terminal != "apple_terminal" {
		return
	}
	terminal := defaults.Send(objc.RegisterName("persistentDomainForName:"), nsString("com.apple.Terminal"))
	profile := terminal.Send(selKey, nsString("Default Window Settings"))
	if profile != 0 {
		windows := terminal.Send(selKey, nsString("Window Settings"))
		if !objc.Send[bool](windows, selKind, nsClass("NSDictionary")) {
			return
		}
		settings := windows.Send(selKey, profile)
		if settings == 0 || !objc.Send[bool](settings, selKind, nsClass("NSDictionary")) {
			return
		}
		if fontData := settings.Send(selKey, nsString("Font")); fontData != 0 && objc.Send[bool](fontData, selKind, nsClass("NSData")) {
			fontObj := nsClass("NSKeyedUnarchiver").Send(
				objc.RegisterName("unarchivedObjectOfClass:fromData:error:"),
				nsClass("NSFont"),
				fontData,
				uintptr(0),
			)
			if fontObj != 0 {
				s.terminalFamily = first(
					goString(fontObj.Send(objc.RegisterName("displayName"))),
					goString(fontObj.Send(objc.RegisterName("fontName"))),
				)
				if pt := objc.Send[float64](fontObj, objc.RegisterName("pointSize")); pt > 0 {
					s.terminalSize = strconv.FormatFloat(pt, 'f', -1, 64)
				}
			}
		}
		if s.terminalFamily == "" {
			s.terminalFamily = goString(settings.Send(selKey, nsString("FontName")))
			s.terminalSize = goString(settings.Send(selKey, nsString("FontSize")).Send(objc.RegisterName("description")))
		}
	}
}

func (p networkPorts) medium(name string) string {
	return p.media[name]
}

func systemLocalAddresses() []row {
	var ports networkPorts
	if framework("Foundation") != 0 {
		withAutoreleasePool(ports.macInterfaces)
	}
	return localAddresses(ports)
}

func (p *networkPorts) macInterfaces() {
	sc := framework("SystemConfiguration")
	if sc == 0 {
		return
	}
	// CFDictionary, CFArray and CFString are toll-free bridged to Foundation.
	copyValue := bind[func(uintptr, objc.ID) objc.ID](sc, "SCDynamicStoreCopyValue")
	ipv4 := copyValue(0, nsString("State:/Network/Global/IPv4"))
	p.primary = goString(ipv4.Send(selKey, nsString("PrimaryInterface")))
	ipv4.Send(selRelease)
	all := bind[func() objc.ID](sc, "SCNetworkInterfaceCopyAll")()
	defer all.Send(selRelease)
	kind := bind[func(objc.ID) objc.ID](sc, "SCNetworkInterfaceGetInterfaceType")
	name := bind[func(objc.ID) objc.ID](sc, "SCNetworkInterfaceGetBSDName")
	p.media = map[string]string{}
	for i, n := 0, int(all.Send(selCount)); i < n; i++ {
		iface := all.Send(selIndex, i)
		bsd := goString(name(iface))
		if bsd == "" {
			continue
		}
		switch goString(kind(iface)) {
		case "IEEE80211":
			p.media[bsd] = wifi
		case "Ethernet":
			if p.media[bsd] == "" {
				p.media[bsd] = ethernet
			}
		}
	}
}
