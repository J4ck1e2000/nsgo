package updater

import "github.com/nsgo-dev/nsgo/core"

// Origin is what NSGo found out, as the app started, about where the running copy came from: its Kind, the Manager and Package that own it, whether that package carries NSGo's direct-release marker (Direct), whether the app may write the directory holding the copy (Writable), and its Path. A probe that failed or ran out of time reports OriginUnknown, naming the Manager and Package it found if any, rather than a guess. Linux, Windows and macOS report one; elsewhere it is the zero Origin, and the build's channel decides how the app updates. On macOS, Path is the app's bundle, and Writable says the app may replace it: its folder and the bundle are writable, and it is neither translocated by Gatekeeper nor on a read-only volume such as the disk image it came on.
//
// Manager is dpkg, pacman, rpm, Nix, Guix, Homebrew, Flatpak or Snap, as each spells itself, setup for a Windows copy NSGo's setup installed, whose Package is the app's ID and which is Direct, or "". nsgo build marks the direct channel's Debian and Arch packages in their metadata, with the control field NSGo-Channel: direct and the .PKGINFO entry xdata = nsgo-channel=direct, rather than with a file they install, so a package a distribution, a PPA or an AUR PKGBUILD builds, from source or from the release's files, is not Direct.
type Origin = core.UpdaterOrigin

// Origin.PackageError reports a known obstacle to installing a Linux package before the policy runs. The default policy offers the release page for a direct package in this case.
const (
	// MissingPkexec means pkexec was not found on PATH.
	MissingPkexec = core.UpdaterMissingPkexec
	// MissingPolkit means the polkit authority could not be reached.
	MissingPolkit = core.UpdaterMissingPolkit
	// MissingAgent means authentication requires an agent and none is available.
	MissingAgent = core.UpdaterMissingAgent
)

// OriginKind is the form an installed copy takes.
type OriginKind = core.UpdaterOriginKind

const (
	// OriginUnknown says a probe failed or ran out of time, or the platform reports nothing.
	OriginUnknown = core.UpdaterOriginUnknown
	// OriginAppImage is an AppImage the app runs from.
	OriginAppImage = core.UpdaterOriginAppImage
	// OriginBinary is an executable no package manager owns.
	OriginBinary = core.UpdaterOriginBinary
	// OriginPackage is a copy Origin.Manager owns.
	OriginPackage = core.UpdaterOriginPackage
	// OriginPortable is a Windows executable no setup installed, run where the user put it.
	OriginPortable = core.UpdaterOriginPortable
	// OriginBundle is a macOS app bundle.
	OriginBundle = core.UpdaterOriginBundle
)

// Action is how an installed copy updates, which the app's update policy chooses (Config.Policy).
type Action = core.UpdaterAction

const (
	// ActionNone leaves the copy to its Manager: it reports ManagedStore with Store naming the Manager, or ManagedChannel when none is known, and checks no feed and keeps no schedule.
	ActionNone = core.UpdaterActionNone
	// ActionPackage installs the release's package through pkexec on Linux (apt-get when available, otherwise dpkg, or pacman for Arch), or runs the release's setup quietly on Windows once the app quits and starts it again: ManagedSelf.
	ActionPackage = core.UpdaterActionPackage
	// ActionReplace replaces the AppImage or portable Windows executable the app runs from, or the macOS app bundle, in place: ManagedSelf.
	ActionReplace = core.UpdaterActionReplace
	// ActionPage offers the release's page, which installs nothing: ManagedPage.
	ActionPage = core.UpdaterActionPage
)

// DefaultPolicy replaces a writable AppImage, portable Windows executable or macOS bundle, and installs the next package for a direct Linux package or Windows setup copy. It offers the release page for a read-only copy, an unowned executable or a direct package with a PackageError, and leaves every other copy to its package manager (ActionNone).
func DefaultPolicy(o Origin) Action { return core.DefaultUpdaterPolicy(o) }
