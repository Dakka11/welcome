VERSION ?= 0.1.0
export VERSION

.PHONY: packages bottle linux-packages
packages: bottle linux-packages

# Homebrew bottles use the build host's OS and architecture.
bottle:
	sh packaging/package.sh bottle

linux-packages:
	sh packaging/package.sh linux
