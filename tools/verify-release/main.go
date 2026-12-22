package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const (
	repository      = "meshcloud/terraform-provider-meshstack"
	keyFile         = ".github/release-signing-key.asc"
	releaseWorkflow = repository + "/.github/workflows/release.yml"
	// The release workflow attests its files since the release after this one.
	lastUnattested = "0.29.3"
)

func main() {
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "Usage: go run ./tools/verify-release [VERSION], default $VERSION or the latest version on the registry")
		os.Exit(2)
	}
	version := os.Getenv("VERSION")
	if len(os.Args) == 2 {
		version = cmp.Or(os.Args[1], version)
	}
	os.Exit(run(version))
}

func run(version string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	r := &reporter{actions: os.Getenv("GITHUB_ACTIONS") == "true"}
	tag, err := verify(ctx, r, version)
	if err != nil {
		r.fail("Error", err.Error(), "")
	}
	r.finish(tag)
	if summaryFile := os.Getenv("GITHUB_STEP_SUMMARY"); summaryFile != "" {
		if err := appendFile(summaryFile, r.summary(tag)); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 1
		}
	}
	if r.count(statusFail) > 0 {
		return 1
	}
	return 0
}

func appendFile(name, text string) error {
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

type release struct {
	version, tag string
	unattested   bool
	download     registryDownload
	// committedKey is empty when the tag has no key file.
	committedKey []byte
	keySource    string
}

func verify(ctx context.Context, r *reporter, version string) (tag string, _ error) {
	if version == "" {
		var err error
		if version, err = latestVersion(ctx); err != nil {
			return "", err
		}
	}
	version = strings.TrimPrefix(version, "v")
	rel := release{version: version, tag: "v" + version, unattested: semver.Compare("v"+version, "v"+lastUnattested) <= 0}
	fmt.Printf("Verifying %s %s\n", repository, rel.tag)

	knownKeys, firstKeyCommit, err := historyKeys(ctx)
	if err != nil {
		return rel.tag, err
	}
	if rel.download, err = fetchDownload(ctx, terraformRegistry, version); err != nil {
		return rel.tag, err
	}
	rel.checkRegistryFiles(r, "Registry files", terraformRegistry.name, rel.download)

	if rel.unattested {
		rel.keySource = fmt.Sprintf("%s as first committed in %.8s (%s predates the committed key)", keyFile, firstKeyCommit, rel.tag)
		rel.committedKey = knownKeys[firstKeyCommit]
	} else {
		rel.keySource = keyFile + " at " + rel.tag
		if rel.committedKey, err = committedKeyAtTag(ctx, rel.tag); err != nil {
			r.fail("Committed key", fmt.Sprintf("%s has no %s", rel.tag, keyFile), err.Error())
		}
	}
	rel.checkRegistryKeys(r, "Registry keys", terraformRegistry.name, armoredKeys(rel.download), knownKeys)
	rel.checkOpenTofu(ctx, r, knownKeys)

	dir, err := os.MkdirTemp("", "verify-release-")
	if err != nil {
		return rel.tag, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var files [3]string
	for i, fileURL := range []string{rel.download.ShasumsURL, rel.download.ShasumsSignatureURL, rel.download.DownloadURL} {
		if files[i], err = downloadFile(ctx, fileURL, dir); err != nil {
			return rel.tag, err
		}
	}
	sums, sig, zip := files[0], files[1], files[2]
	rel.checkSignature(r, sums, sig)
	if err := rel.checkChecksum(r, sums, zip); err != nil {
		return rel.tag, err
	}
	for _, file := range []string{sig, sums, zip} {
		rel.checkAttestation(ctx, r, file)
	}
	return rel.tag, nil
}

func (rel release) releaseURL() string {
	return "https://github.com/" + repository + "/releases/download/" + rel.tag + "/"
}

func (rel release) checkRegistryFiles(r *reporter, check, source string, download registryDownload) {
	ok := true
	for _, file := range []struct{ field, url string }{
		{"download_url", download.DownloadURL},
		{"shasums_url", download.ShasumsURL},
		{"shasums_signature_url", download.ShasumsSignatureURL},
	} {
		if !strings.HasPrefix(file.url, rel.releaseURL()) {
			r.fail(check, fmt.Sprintf("%s %s %s is not on the GitHub release %s", source, file.field, file.url, rel.tag), "")
			ok = false
		}
	}
	if ok {
		r.pass(check, source+" points to the files of the GitHub release "+rel.tag)
	}
}

func (rel release) checkOpenTofu(ctx context.Context, r *reporter, knownKeys map[string][]byte) {
	download, err := fetchDownload(ctx, openTofuRegistry, rel.version)
	switch {
	case err != nil:
		r.fail("OpenTofu files", fmt.Sprintf("OpenTofu users cannot install %s", rel.tag), err.Error())
	case download.Shasum != rel.download.Shasum:
		r.fail("OpenTofu files", fmt.Sprintf("%s lists the checksum %s for %s, the %s %s",
			openTofuRegistry.name, download.Shasum, download.Filename, terraformRegistry.name, rel.download.Shasum), "")
	default:
		rel.checkRegistryFiles(r, "OpenTofu files", openTofuRegistry.name, download)
	}

	keys, dirs, err := openTofuKeys(ctx)
	if err != nil {
		r.fail("OpenTofu keys", "cannot read the keys of opentofu/registry", err.Error())
		return
	}
	rel.checkRegistryKeys(r, "OpenTofu keys", "opentofu/registry ("+strings.Join(dirs, ", ")+")", keys, knownKeys)
}

func armoredKeys(download registryDownload) [][]byte {
	keys := make([][]byte, 0, len(download.SigningKeys.GPGPublicKeys))
	for _, key := range download.SigningKeys.GPGPublicKeys {
		keys = append(keys, []byte(key.ASCIIArmor))
	}
	return keys
}

// checkRegistryKeys compares primary key fingerprints, so a key that gained a subkey or user ID still matches.
func (rel release) checkRegistryKeys(r *reporter, check, source string, keys [][]byte, knownKeys map[string][]byte) {
	var registry, known, committed []string
	var unreadable []string
	for _, key := range keys {
		fingerprints, err := primaryFingerprints(key)
		if err != nil {
			unreadable = append(unreadable, err.Error())
		}
		registry = append(registry, fingerprints...)
	}
	for _, key := range knownKeys {
		fingerprints, _ := primaryFingerprints(key)
		known = append(known, fingerprints...)
	}
	if len(rel.committedKey) > 0 {
		committed, _ = primaryFingerprints(rel.committedKey)
	}
	unknown, ok := checkRegistryKeys(registry, committed, known)
	if ok && len(unreadable) == 0 {
		r.pass(check, fmt.Sprintf("%s lists the signing key %s of %s, and otherwise only keys from the history of %s",
			source, strings.Join(committed, " "), rel.keySource, keyFile))
		return
	}
	r.fail(check, fmt.Sprintf("%s signing keys [%s] must include %s [%s] and no key outside the history of %s [%s]",
		source, strings.Join(registry, " "), rel.keySource, strings.Join(committed, " "), keyFile, strings.Join(unknown, " ")),
		strings.Join(unreadable, "\n"))
}

func (rel release) checkSignature(r *reporter, sums, sig string) {
	name := filepath.Base(sig)
	if fingerprints, _ := primaryFingerprints(rel.committedKey); len(fingerprints) == 0 {
		r.fail("Signature", name+" not checked: no committed key", "")
		return
	}
	signed, err := os.Open(sums)
	if err != nil {
		r.fail("Signature", name+" not checked", err.Error())
		return
	}
	defer func() { _ = signed.Close() }()
	signature, err := os.Open(sig)
	if err != nil {
		r.fail("Signature", name+" not checked", err.Error())
		return
	}
	defer func() { _ = signature.Close() }()
	if err := verifySignature(rel.committedKey, signed, signature); err != nil {
		r.fail("Signature", fmt.Sprintf("%s does not verify with %s: %v", name, rel.keySource, err), "")
		return
	}
	r.pass("Signature", fmt.Sprintf("%s is a valid signature by %s", name, rel.keySource))
}

func (rel release) checkChecksum(r *reporter, sums, zip string) error {
	digest, err := sha256File(zip)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(sums)
	if err != nil {
		return err
	}
	filename, registryDigest := rel.download.Filename, rel.download.Shasum
	if digest == registryDigest && sumsList(string(content), digest, filename) {
		r.pass("Checksum", fmt.Sprintf("%s matches the registry checksum and %s", filename, filepath.Base(sums)))
		return nil
	}
	var listed []string
	for line := range strings.Lines(string(content)) {
		if strings.Contains(line, filename) {
			listed = append(listed, strings.TrimSpace(line))
		}
	}
	r.fail("Checksum", fmt.Sprintf("%s has digest %s, the registry lists %s; %s lists: %s",
		filename, digest, registryDigest, filepath.Base(sums), strings.Join(listed, " ")), "")
	return nil
}

func sha256File(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sumsList(sums, digest, filename string) bool {
	for line := range strings.Lines(sums) {
		if strings.TrimSuffix(line, "\n") == digest+"  "+filename {
			return true
		}
	}
	return false
}

func (rel release) checkAttestation(ctx context.Context, r *reporter, file string) {
	name := filepath.Base(file)
	check := "Attestation " + name
	out, err := exec.CommandContext(ctx, "gh", "attestation", "verify", file, // NOSONAR
		"--repo", repository, "--signer-workflow", releaseWorkflow,
		"--source-ref", "refs/tags/"+rel.tag, "--deny-self-hosted-runners").CombinedOutput()
	switch {
	case err == nil:
		r.pass(check, fmt.Sprintf("%s has a build provenance attestation from release.yml at %s", name, rel.tag))
	case rel.unattested:
		r.skip(check, fmt.Sprintf("%s has no attestation, as expected: %s was released before the release workflow attested its files", name, rel.tag), string(out))
	default:
		r.fail(check, fmt.Sprintf("%s has no valid attestation from release.yml at %s", name, rel.tag), string(out))
	}
}
