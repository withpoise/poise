package stele

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

// nodeBuiltinModules are the built-in modules of Node.js 24, the runtime the
// npm package requires, as `module.builtinModules` lists them.
var nodeBuiltinModules = []string{
	"assert", "assert/strict", "async_hooks", "buffer", "child_process", "cluster", "console", "constants",
	"crypto", "dgram", "diagnostics_channel", "dns", "dns/promises", "domain", "events", "fs", "fs/promises",
	"http", "http2", "https", "inspector", "inspector/promises", "module", "net", "os", "path", "path/posix",
	"path/win32", "perf_hooks", "process", "punycode", "querystring", "readline", "readline/promises", "repl",
	"stream", "stream/consumers", "stream/promises", "stream/web", "string_decoder", "sys", "timers",
	"timers/promises", "tls", "trace_events", "tty", "url", "util", "util/types", "v8", "vm", "wasi",
	"worker_threads", "zlib",
}

// packageManifest is what external resolution reads from a package.json: the
// names of the packages it declares.
type packageManifest struct {
	packages map[string]bool
}

// goModule is what external resolution reads from the root go.mod: the
// module path, the required modules, the modules replaced by a local
// directory, and whether a go.work file redirects modules.
type goModule struct {
	path      string
	required  []string
	local     map[string]bool
	workspace bool
}

// external reports whether a dependency that resolves to no repository path
// is outside the repository by a rule Stele can check: a Node.js built-in, a
// package a package.json of the file's directory or above declares, the Go
// standard library, a Go module the root go.mod requires and nothing
// redirects to a local directory, or a Swift module from Apple's SDK or a
// declared product, or a known Kotlin/JVM import prefix. Any other language
// has no such rule.
//
// @implements req.execution.d85821ab7d86 Recognize external dependencies
// @implements req.execution.c43e9a7d8120 Recognize external Kotlin imports
func (inputs *inputContext) external(file, language, specifier string) bool {
	if strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/") {
		return false
	}
	switch language {
	case "typescript", "javascript":
		if strings.HasPrefix(specifier, "node:") || slices.Contains(nodeBuiltinModules, specifier) {
			return true
		}
		return inputs.declaredPackage(parentDirectory(file), packageName(specifier))
	case "go":
		first, _, _ := strings.Cut(specifier, "/")
		if !strings.Contains(first, ".") {
			return true
		}
		return inputs.requiredModule(specifier)
	case "kotlin":
		return slices.ContainsFunc(kotlinExternalPrefixes, func(prefix string) bool {
			return strings.HasPrefix(specifier, prefix)
		})
	case "swift":
		return inputs.externalSwiftModule(file, specifier)
	default:
		return false
	}
}

// kotlinExternalPrefixes are the Kotlin, JVM, Android, and test-library
// namespaces that core recognizes when the adapter cannot resolve an import.
var kotlinExternalPrefixes = []string{
	"kotlin.", "kotlinx.", "java.", "javax.", "jdk.", "android.", "androidx.", "dalvik.",
	"com.android.", "com.google.android.", "org.junit.", "junit.", "org.jetbrains.", "org.intellij.", "org.hamcrest.",
}

// packageName is the package part of a bare specifier: `name` or
// `@scope/name`.
func packageName(specifier string) string {
	segments := strings.Split(specifier, "/")
	if strings.HasPrefix(specifier, "@") && len(segments) > 1 {
		return segments[0] + "/" + segments[1]
	}
	return segments[0]
}

// declaredPackage reports whether a package.json in a directory or above it
// up to the root declares a package.
func (inputs *inputContext) declaredPackage(directory, name string) bool {
	for {
		if inputs.manifest(path.Join(directory, "package.json")).packages[name] {
			return true
		}
		if directory == "." {
			return false
		}
		directory = parentDirectory(directory)
	}
}

// manifest reads the declared packages of a package.json, once.
func (inputs *inputContext) manifest(relative string) packageManifest {
	if manifest, known := inputs.manifests[relative]; known {
		return manifest
	}
	manifest := packageManifest{packages: map[string]bool{}}
	var fields map[string]json.RawMessage
	content, err := inputs.repo.readFile(inputs.absolute(relative))
	if err == nil && json.Unmarshal(content, &fields) == nil {
		for _, key := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
			var packages map[string]json.RawMessage
			if json.Unmarshal(fields[key], &packages) == nil {
				for name := range packages {
					manifest.packages[name] = true
				}
			}
		}
	}
	inputs.manifests[relative] = manifest
	return manifest
}

// requiredModule reports whether an import path lies in a module the root
// go.mod requires, outside the root module, with no local replacement and no
// go.work file.
func (inputs *inputContext) requiredModule(specifier string) bool {
	module := inputs.goModule()
	within := func(modulePath string) bool {
		return modulePath != "" && (specifier == modulePath || strings.HasPrefix(specifier, modulePath+"/"))
	}
	if module.workspace || within(module.path) {
		return false
	}
	longest := ""
	for _, required := range module.required {
		if within(required) && len(required) > len(longest) {
			longest = required
		}
	}
	return longest != "" && !module.local[longest]
}

// goModule reads the root go.mod and whether a go.work file exists, once.
func (inputs *inputContext) goModule() goModule {
	if inputs.module != nil {
		return *inputs.module
	}
	module := parseGoModule(inputs.repo.readFile(inputs.absolute("go.mod")))
	module.workspace = inputs.digest("go.work") != absentFile
	inputs.module = &module
	return module
}

// parseGoModule reads the module, require, and replace directives of a
// go.mod, in their single-line and block forms. A replacement whose target
// is a path starting with ./, ../, or / is local.
func parseGoModule(content []byte, err error) goModule {
	module := goModule{local: map[string]bool{}}
	if err != nil {
		return module
	}
	block := ""
	for line := range strings.SplitSeq(string(content), "\n") {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		switch {
		case len(fields) == 0:
			continue
		case fields[0] == ")":
			block = ""
			continue
		case len(fields) == 2 && fields[1] == "(":
			block = fields[0]
			continue
		case block == "":
			module.directive(fields[0], fields[1:])
		default:
			module.directive(block, fields)
		}
	}
	return module
}

// directive records one module, require, or replace directive's fields.
func (module *goModule) directive(name string, fields []string) {
	switch {
	case len(fields) == 0:
	case name == "module":
		module.path = strings.Trim(fields[0], `"`)
	case name == "require":
		module.required = append(module.required, fields[0])
	case name == "replace":
		arrow := slices.Index(fields, "=>")
		if arrow > 0 && arrow+1 < len(fields) {
			target := fields[arrow+1]
			if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || strings.HasPrefix(target, "/") {
				module.local[fields[0]] = true
			}
		}
	}
}

// appleModules are the Apple SDK and Swift toolchain modules a Swift import
// may name without the project declaring them, for macOS, iOS, iPadOS,
// tvOS, watchOS, and visionOS, and the Linux toolchain's C library modules.
var appleModules = []string{
	"AVFoundation", "AVKit", "Accelerate", "Accessibility", "Accounts", "AppIntents", "AppKit",
	"AppTrackingTransparency", "AppleArchive", "AuthenticationServices", "AutomaticAssessmentConfiguration",
	"BackgroundAssets", "BackgroundTasks", "BusinessChat", "CallKit", "Carbon", "CarPlay", "Charts", "ClassKit",
	"CloudKit", "Cocoa", "Collaboration", "Combine", "Compression", "Contacts", "ContactsUI", "CoreAudio",
	"CoreAudioKit", "CoreBluetooth", "CoreData", "CoreFoundation", "CoreGraphics", "CoreHaptics", "CoreImage",
	"CoreLocation", "CoreLocationUI", "CoreML", "CoreMIDI", "CoreMedia", "CoreMotion", "CoreNFC", "CoreServices",
	"CoreSpotlight", "CoreTelephony", "CoreText", "CoreTransferable", "CoreVideo", "CoreWLAN", "CryptoKit",
	"CryptoTokenKit", "DataDetection", "DeveloperToolsSupport", "DeviceActivity", "DeviceCheck", "Darwin",
	"Dispatch", "Distributed", "EventKit", "EventKitUI", "ExtensionFoundation", "ExtensionKit",
	"ExternalAccessory", "FamilyControls", "FileProvider", "FileProviderUI", "Foundation", "FoundationEssentials",
	"FoundationNetworking", "FoundationXML", "GameController", "GameKit", "GameplayKit", "Glibc", "GroupActivities",
	"HealthKit", "HomeKit", "IOKit", "IOSurface", "ImageCaptureCore", "ImageIO", "Intents", "IntentsUI",
	"JavaScriptCore", "LinkPresentation", "LocalAuthentication", "MLCompute", "MapKit", "MediaPlayer",
	"MessageUI", "Messages", "Metal", "MetalKit", "MetalPerformanceShaders", "MetricKit", "ModelIO",
	"MultipeerConnectivity", "Musl", "MusicKit", "NaturalLanguage", "Network", "NetworkExtension",
	"NotificationCenter", "ObjectiveC", "Observation", "OSLog", "PDFKit", "PassKit", "PencilKit", "Photos",
	"PhotosUI", "PushKit", "QuartzCore", "QuickLook", "QuickLookThumbnailing", "QuickLookUI", "RealityKit",
	"RegexBuilder", "ReplayKit", "SafariServices", "SceneKit", "ScreenCaptureKit", "Security",
	"SensitiveContentAnalysis",
	"ServiceManagement", "SharedWithYou", "Social", "SoundAnalysis", "Speech", "SpriteKit", "StoreKit", "Swift",
	"SwiftData", "SwiftUI", "Synchronization", "SystemConfiguration", "TabularData", "Testing", "TipKit", "UIKit",
	"UniformTypeIdentifiers", "UserNotifications", "UserNotificationsUI", "VideoToolbox", "Vision", "VisionKit",
	"WatchConnectivity", "WatchKit", "WeatherKit", "WebKit", "WidgetKit", "XCTest", "os",
}

// packageProductPattern finds a product dependency in a Package.swift, and
// xcodeProductPattern one in an Xcode project's project.pbxproj.
var (
	packageProductPattern = regexp.MustCompile(`\.product\(\s*name:\s*"([^"]+)"`)
	xcodeProductPattern   = regexp.MustCompile(`productName = "?([A-Za-z_][A-Za-z0-9_]*)"?;`)
)

// externalSwiftModule reports whether a Swift import names a module from
// outside the repository: an Apple SDK or toolchain module, a module whose
// name starts with an underscore, or a product that the nearest Package.swift
// or the project.pbxproj of an Xcode project whose folder holds the file
// names.
//
// @implements req.execution.d85821ab7d86 Recognize external Swift imports
func (inputs *inputContext) externalSwiftModule(file, specifier string) bool {
	module, _, _ := strings.Cut(specifier, ".")
	if strings.HasPrefix(module, "_") || slices.Contains(appleModules, module) {
		return true
	}
	for directory := parentDirectory(file); ; directory = parentDirectory(directory) {
		if inputs.digest(path.Join(directory, "Package.swift")) != absentFile {
			if slices.Contains(inputs.products(path.Join(directory, "Package.swift"), packageProductPattern), module) {
				return true
			}
			break
		}
		if directory == "." {
			break
		}
	}
	for directory := parentDirectory(file); ; directory = parentDirectory(directory) {
		_, folders := inputs.listing(directory)
		for _, folder := range folders {
			pbxproj := path.Join(directory, folder, "project.pbxproj")
			if strings.HasSuffix(folder, ".xcodeproj") &&
				slices.Contains(inputs.products(pbxproj, xcodeProductPattern), module) {
				return true
			}
		}
		if directory == "." {
			return false
		}
	}
}

// products reads the product names a manifest or project file declares.
func (inputs *inputContext) products(file string, pattern *regexp.Regexp) []string {
	content, err := inputs.repo.readFile(inputs.absolute(file))
	if err != nil {
		return nil
	}
	names := make([]string, 0)
	for _, match := range pattern.FindAllStringSubmatch(string(content), -1) {
		names = append(names, match[1])
	}
	return names
}

// swiftConfigurationFiles lists the Swift manifests and project files of a
// directory that a Swift execution reads: Package.swift and Package.resolved,
// and each Xcode project's project.pbxproj and its package resolution.
func swiftConfigurationFiles(directory string, names, folders []string) []string {
	files := make([]string, 0)
	for _, name := range names {
		if name == "Package.swift" || name == "Package.resolved" {
			files = append(files, path.Join(directory, name))
		}
	}
	for _, folder := range folders {
		if strings.HasSuffix(folder, ".xcodeproj") {
			files = append(files, path.Join(directory, folder, "project.pbxproj"),
				path.Join(directory, folder, "project.xcworkspace", "xcshareddata", "swiftpm", "Package.resolved"))
		}
	}
	return files
}
