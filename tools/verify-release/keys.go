package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"

	"github.com/ProtonMail/go-crypto/openpgp"
	pgperrors "github.com/ProtonMail/go-crypto/openpgp/errors"
)

func command(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output() // NOSONAR
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		err = errors.New(strings.TrimSpace(string(exitErr.Stderr)))
	}
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// historyKeys returns every version of the key file that HEAD reaches by commit, and the commit that added it first.
func historyKeys(ctx context.Context) (keys map[string][]byte, firstCommit string, _ error) {
	out, err := command(ctx, "git", "log", "--format=%H", "--", keyFile)
	if err != nil {
		return nil, "", err
	}
	keys = map[string][]byte{}
	for commit := range strings.FieldsSeq(string(out)) {
		if key, err := command(ctx, "git", "show", commit+":"+keyFile); err == nil {
			keys[commit] = key
		}
	}
	out, err = command(ctx, "git", "log", "--diff-filter=A", "--format=%H", "--", keyFile)
	if err != nil {
		return nil, "", err
	}
	if commits := strings.Fields(string(out)); len(commits) > 0 {
		firstCommit = commits[len(commits)-1]
	}
	return keys, firstCommit, nil
}

// openTofuKeys returns the keys that opentofu/registry holds for the namespace and for the provider, which
// OpenTofu checks provider signatures with.
func openTofuKeys(ctx context.Context) (keys [][]byte, dirs []string, _ error) {
	for _, dir := range []string{"keys/m/meshcloud", "keys/m/meshcloud/meshstack"} {
		out, err := command(ctx, "gh", "api", "repos/opentofu/registry/contents/"+dir,
			"--jq", `.[] | select(.type == "file" and (.name | endswith(".asc"))) | .path`)
		if err != nil && strings.Contains(err.Error(), "HTTP 404") {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		dirs = append(dirs, dir)
		for file := range strings.FieldsSeq(string(out)) {
			key, err := command(ctx, "gh", "api", "-H", "Accept: application/vnd.github.raw", "repos/opentofu/registry/contents/"+file)
			if err != nil {
				return nil, nil, err
			}
			keys = append(keys, key)
		}
	}
	return keys, dirs, nil
}

func committedKeyAtTag(ctx context.Context, tag string) ([]byte, error) {
	return command(ctx, "gh", "api", "-H", "Accept: application/vnd.github.raw",
		"repos/"+repository+"/contents/"+keyFile+"?ref="+tag)
}

func primaryFingerprints(armored []byte) ([]string, error) {
	entities, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(armored))
	if err != nil {
		return nil, err
	}
	fingerprints := make([]string, 0, len(entities))
	for _, entity := range entities {
		fingerprints = append(fingerprints, strings.ToUpper(hex.EncodeToString(entity.PrimaryKey.Fingerprint)))
	}
	slices.Sort(fingerprints)
	return slices.Compact(fingerprints), nil
}

// checkRegistryKeys accepts the registry keys when they include every committed key and only known keys.
func checkRegistryKeys(registry, committed, known []string) (unknown []string, ok bool) {
	for _, fingerprint := range registry {
		if !slices.Contains(known, fingerprint) {
			unknown = append(unknown, fingerprint)
		}
	}
	for _, fingerprint := range committed {
		if !slices.Contains(registry, fingerprint) {
			return unknown, false
		}
	}
	return unknown, len(committed) > 0 && len(unknown) == 0
}

// verifySignature checks a binary detached signature the way Terraform checks provider signatures.
func verifySignature(armoredKey []byte, signed io.Reader, signature io.Reader) error {
	keyring, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(armoredKey))
	if err != nil {
		return err
	}
	_, err = openpgp.CheckDetachedSignature(keyring, signed, signature, nil)
	// Terraform accepts a key that expired after it signed; go-crypto checks the expiry last.
	if errors.Is(err, pgperrors.ErrKeyExpired) {
		return nil
	}
	return err
}
