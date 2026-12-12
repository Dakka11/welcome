//go:build !darwin

package main

func systemDisk() diskStats { return diskUsage("/") }

func systemLocalAddresses() []row { return localAddresses(networkPorts{}) }
