package compiler

import (
	"slices"

	"corvus/control/internal/store"
)

// Response compression algorithms, in the order the gateway prefers them when a client
// accepts several (the filter order of the OpenResty build, deploy/openresty/build.sh).
var compressionAlgorithms = []string{"zstd", "br", "gzip"}

// compressionDirective is the nginx directive that switches an algorithm on or off.
var compressionDirective = map[string]string{"gzip": "gzip", "br": "brotli", "zstd": "zstd"}

// DefaultCompression is the CORVUS_COMPRESSION default: every algorithm.
func DefaultCompression() []string { return []string{"gzip", "br", "zstd"} }

// KnownCompression reports whether alg is an algorithm name CORVUS_COMPRESSION accepts.
func KnownCompression(alg string) bool { return slices.Contains(compressionAlgorithms, alg) }

// Compresses reports whether the gateway offers alg (nil Compression: all of them).
func (p Paths) Compresses(alg string) bool {
	if p.Compression == nil {
		return KnownCompression(alg)
	}
	return slices.Contains(p.Compression, alg)
}

// AltSvcPort is the UDP port announced to browsers for HTTP/3.
func (p Paths) AltSvcPort() int {
	if p.HTTP3Port > 0 {
		return p.HTTP3Port
	}
	return p.HTTPSPort
}

// compressionOff returns the directives that turn compression off for a host: none while
// the host compresses. Only algorithms the gateway offers are listed, and a directive the
// advanced configuration sets itself at server level is left to it (nginx rejects a
// duplicate). An advanced configuration with "gzip off;" (common in NPM setups) meant "no
// compression" before Brotli and Zstandard existed, so it turns those off as well.
func (p Paths) compressionOff(h *store.ProxyHost) []string {
	off := !h.Gzip
	if args := topLevelArgs(h.AdvancedConfig, "gzip"); len(args) == 1 && args[0] == "off" {
		off = true
	}
	if !off {
		return nil
	}
	var out []string
	for _, alg := range DefaultCompression() {
		d := compressionDirective[alg]
		if !p.Compresses(alg) || topLevelDirective(h.AdvancedConfig, d) {
			continue
		}
		out = append(out, d+" off;")
	}
	return out
}

// http3On reports whether a host is served over HTTP/3: the gateway allows it, the host
// has it switched on and its certificate files exist (an ACME order may be pending).
func (p Paths) http3On(h *store.ProxyHost, certDir string) bool {
	return p.HTTP3 && h.HTTP3 && certDir != ""
}
