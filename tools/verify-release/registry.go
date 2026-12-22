package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"

	clienthttp "github.com/meshcloud/meshstack-cli/client/http"
	"golang.org/x/mod/semver"
)

type registry struct {
	name string
	url  *url.URL
}

var (
	terraformRegistry = registry{"Terraform Registry", &url.URL{Scheme: "https", Host: "registry.terraform.io", Path: "/v1/providers/meshcloud/meshstack"}}
	openTofuRegistry  = registry{"OpenTofu registry", &url.URL{Scheme: "https", Host: "registry.opentofu.org", Path: "/v1/providers/meshcloud/meshstack"}}
)

var httpClient = clienthttp.NewClient(clienthttp.UserAgent{GitHubRepo: "tools/verify-release", Version: "v0"})

type registryDownload struct {
	Filename            string `json:"filename"`
	DownloadURL         string `json:"download_url"`
	ShasumsURL          string `json:"shasums_url"`
	ShasumsSignatureURL string `json:"shasums_signature_url"`
	Shasum              string `json:"shasum"`
	SigningKeys         struct {
		GPGPublicKeys []struct {
			ASCIIArmor string `json:"ascii_armor"`
		} `json:"gpg_public_keys"`
	} `json:"signing_keys"`
}

func get(ctx context.Context, u *url.URL) (io.ReadCloser, error) {
	return httpClient.DoRequest(ctx, clienthttp.MethodGet, u, clienthttp.Retryable(clienthttp.RetryOnTransient))
}

func latestVersion(ctx context.Context) (string, error) {
	type version struct {
		Version string `json:"version"`
	}
	type versions struct {
		Versions []version `json:"versions"`
	}
	got, err := clienthttp.UnmarshalJsonBody[versions](get(ctx, terraformRegistry.url.JoinPath("versions")))
	if err != nil {
		return "", fmt.Errorf("cannot list the registry versions: %w", err)
	}
	if len(got.Versions) == 0 {
		return "", errors.New("the registry lists no version")
	}
	latest := slices.MaxFunc(got.Versions, func(a, b version) int {
		return semver.Compare("v"+a.Version, "v"+b.Version)
	})
	return latest.Version, nil
}

func fetchDownload(ctx context.Context, reg registry, version string) (registryDownload, error) {
	got, err := clienthttp.UnmarshalJsonBody[registryDownload](get(ctx, reg.url.JoinPath(version, "download", "linux", "amd64")))
	if err != nil {
		return got, fmt.Errorf("cannot read the %s download of %s: %w", reg.name, version, err)
	}
	return got, nil
}

// downloadFile saves the file at rawURL in dir, under the last element of the URL path.
func downloadFile(ctx context.Context, rawURL, dir string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	name := path.Base(u.Path)
	if name == "/" || name == "." || name == ".." {
		return "", fmt.Errorf("%s names no file", rawURL)
	}
	body, err := get(ctx, u)
	if err != nil {
		return "", fmt.Errorf("cannot download %s: %w", rawURL, err)
	}
	defer func() { _ = body.Close() }()
	file := filepath.Join(dir, name)
	out, err := os.Create(file)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, body)
	if err = errors.Join(err, out.Close()); err != nil {
		return "", fmt.Errorf("cannot download %s: %w", rawURL, err)
	}
	return file, nil
}
