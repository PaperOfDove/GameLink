// Command vlan-pack builds the deterministic official virtual-lan extension
// archive from a prepared staging directory. It is a build/CI helper only and is
// not shipped inside the archive. It validates the layout against
// pkg/extmanifest (including VerifyVLANPackage on the finished bytes) so the
// produced zip is guaranteed to match the official manifest verifier.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/game-link/game-link/pkg/extmanifest"
)

// Deterministic zip metadata: 1980-01-01 00:00:00 (the DOS epoch), fixed order,
// fixed compression (Deflate default level), fixed permissions (0644), no
// extra fields/comments. Building the same staged inputs twice yields identical
// bytes on a given Go toolchain.
var (
	fixedZipTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	packOrder    = []string{
		"extension.json",
		"gamelink-vlan-helper.exe",
		"wintun.dll",
		"LICENSE",
		"THIRD_PARTY_NOTICES.txt",
		"wintun.sys",
		"README.txt",
	}
)

type packResult struct {
	Path   string
	Size   int64
	SHA256 string
	Files  []string
}

// inspectStaging validates that dir contains only allowed root-level regular
// package files with all required entries present.
func inspectStaging(dir string) ([]os.FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read staging directory: %w", err)
	}
	if len(entries) > extmanifest.MaxVLANPackageEntries {
		return nil, fmt.Errorf("staging directory has %d entries (max %d)", len(entries), extmanifest.MaxVLANPackageEntries)
	}
	present := map[string]os.FileInfo{}
	for _, e := range entries {
		name := e.Name()
		if !extmanifest.IsAllowedVLANPackageFile(name) {
			return nil, fmt.Errorf("staging contains disallowed entry %q (only v1 allowlisted root files may be packaged)", name)
		}
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !e.Type().IsRegular() {
			return nil, fmt.Errorf("staging entry %q is not a regular file", name)
		}
		info, err := e.Info()
		if err != nil {
			return nil, fmt.Errorf("stat staging entry %q: %w", name, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("staging entry %q is not a regular file", name)
		}
		if info.Size() > extmanifest.MaxVLANPackageFileBytes {
			return nil, fmt.Errorf("staging entry %q exceeds %d bytes", name, extmanifest.MaxVLANPackageFileBytes)
		}
		present[name] = info
	}
	for _, req := range extmanifest.VLANRequiredFiles() {
		if _, ok := present[req]; !ok {
			return nil, fmt.Errorf("staging is missing required file %q", req)
		}
	}
	ordered := make([]os.FileInfo, 0, len(present))
	names := make([]string, 0, len(present))
	for _, name := range packOrder {
		if info, ok := present[name]; ok {
			ordered = append(ordered, info)
			names = append(names, name)
		}
	}
	return ordered, nil
}

func buildZipBytes(stagingDir string) ([]byte, *packResult, error) {
	infos, err := inspectStaging(stagingDir)
	if err != nil {
		return nil, nil, err
	}
	metaBytes, err := os.ReadFile(filepath.Join(stagingDir, extmanifest.PackageMetadataFilename))
	if err != nil {
		return nil, nil, err
	}
	meta, err := extmanifest.ParsePackageMetadata(metaBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("extension.json: %w", err)
	}
	if meta.ID != extmanifest.ExtensionIDVirtualLAN || meta.Version != extmanifest.ExtensionVersionVirtualLAN {
		return nil, nil, fmt.Errorf("vlan-pack only supports %s %s (got %s %s)", extmanifest.ExtensionIDVirtualLAN, extmanifest.ExtensionVersionVirtualLAN, meta.ID, meta.Version)
	}
	// v1 official virtual-lan contract values (docs/extensions.md §9.2).
	if meta.MinClientVersion != "0.2.5" || meta.MinServerVersion != "0.2.5" {
		return nil, nil, fmt.Errorf("extension.json min_client_version/min_server_version must both be 0.2.5 (got %q/%q)", meta.MinClientVersion, meta.MinServerVersion)
	}
	if len(meta.Platforms) != 1 || meta.Platforms[0] != extmanifest.PlatformWindows {
		return nil, nil, fmt.Errorf("extension.json platforms must be exactly [%q]", extmanifest.PlatformWindows)
	}
	if meta.HelperExecutable != extmanifest.VLANHelperExecutable || meta.ServiceName != extmanifest.VLANServiceName || meta.WintunDLL != extmanifest.VLANWintunDLL {
		return nil, nil, fmt.Errorf("extension.json helper/service/wintun names must match the official contract")
	}

	// Write the archive to a temporary file in the output's directory, then
	// rename atomically after verification. Use bytes.Buffer? Archives are
	// small (<100 MiB); streaming to a file keeps memory bounded.
	tmp, err := os.CreateTemp(filepath.Dir(stagingDir), ".vlan-pack-*.zip")
	if err != nil {
		// Fall back to the system temp directory if the staging parent is not writable.
		tmp, err = os.CreateTemp("", "vlan-pack-*.zip")
		if err != nil {
			return nil, nil, fmt.Errorf("create temp archive: %w", err)
		}
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	zw := zip.NewWriter(tmp)
	var totalUncompressed uint64
	for _, info := range infos {
		name := info.Name()
		path := filepath.Join(stagingDir, name)
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		}
		hdr.Modified = fixedZipTime
		hdr.ModifiedDate = 0x0021 // 1980-01-01
		hdr.ModifiedTime = 0x0000
		hdr.SetMode(0o644)
		hdr.Extra = nil
		hdr.Comment = ""
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, nil, fmt.Errorf("create zip entry %q: %w", name, err)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, fmt.Errorf("open %q: %w", name, err)
		}
		n, err := io.Copy(w, f)
		cerr := f.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("compress %q: %w", name, err)
		}
		if cerr != nil {
			return nil, nil, fmt.Errorf("close %q: %w", name, cerr)
		}
		if uint64(n) != uint64(info.Size()) {
			return nil, nil, fmt.Errorf("entry %q size changed during packaging (read %d, stat %d)", name, n, info.Size())
		}
		totalUncompressed += uint64(n)
		if totalUncompressed > extmanifest.MaxVLANPackageUncompressedBytes {
			return nil, nil, fmt.Errorf("staged files exceed maximum uncompressed package size")
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, fmt.Errorf("finalize zip: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return nil, nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	data, err := io.ReadAll(tmp)
	if err != nil {
		return nil, nil, err
	}
	sum := sha256.Sum256(data)
	res := &packResult{
		Size:   int64(len(data)),
		SHA256: hex.EncodeToString(sum[:]),
	}
	for _, info := range infos {
		res.Files = append(res.Files, info.Name())
	}
	// Verify with the shared official package verifier using a synthetic
	// manifest entry built only from the staged metadata (no signature here).
	entry := extmanifest.Extension{
		ID:               meta.ID,
		Name:             meta.Name,
		Description:      meta.Description,
		Version:          meta.Version,
		ReleaseTag:       extmanifest.VLANReleaseTag,
		AssetName:        extmanifest.VLANAssetName,
		DownloadURL:      extmanifest.DownloadURLFor(extmanifest.VLANReleaseTag, extmanifest.VLANAssetName),
		Size:             res.Size,
		SHA256:           res.SHA256,
		MinClientVersion: meta.MinClientVersion,
		MinServerVersion: meta.MinServerVersion,
		Platforms:        append([]string(nil), meta.Platforms...),
	}
	if _, err := extmanifest.VerifyVLANPackage(data, entry); err != nil {
		return nil, nil, fmt.Errorf("self-check against pkg/extmanifest.VerifyVLANPackage failed: %w", err)
	}
	// Also make sure bytes re-read from the temp file are what we verified.
	return data, res, nil
}

// Pack writes the deterministic archive to outFile. On any validation error no
// output file is left behind.
func Pack(stagingDir, outFile string) (*packResult, error) {
	if strings.TrimSpace(outFile) == "" {
		return nil, errors.New("output zip path is empty")
	}
	data, res, err := buildZipBytes(stagingDir)
	if err != nil {
		return nil, err
	}
	absOut, err := filepath.Abs(outFile)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absOut), 0o755); err != nil {
		return nil, fmt.Errorf("create output directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(absOut), ".vlan-pack-out-*.zip")
	if err != nil {
		return nil, fmt.Errorf("create output temp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpName, absOut); err != nil {
		// Windows cannot rename over an existing file.
		_ = os.Remove(absOut)
		if err2 := os.Rename(tmpName, absOut); err2 != nil {
			return nil, fmt.Errorf("write output zip: %w", err)
		}
	}
	cleanup = false
	res.Path = absOut
	return res, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vlan-pack", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("Dir", "", "staging directory containing the extension root files")
	out := fs.String("Out", "", "output zip path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *dir == "" || *out == "" {
		fmt.Fprintln(stderr, "vlan-pack: -Dir and -Out are required")
		return 2
	}
	res, err := Pack(*dir, *out)
	if err != nil {
		fmt.Fprintf(stderr, "vlan-pack: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "package=%s\n", res.Path)
	fmt.Fprintf(stdout, "size=%d\n", res.Size)
	fmt.Fprintf(stdout, "sha256=%s\n", res.SHA256)
	sorted := append([]string(nil), res.Files...)
	sort.Strings(sorted)
	fmt.Fprintf(stdout, "files=%s\n", strings.Join(sorted, ","))
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
