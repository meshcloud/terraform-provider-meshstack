package main

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/meshcloud/meshstack-cli/client"
)

// tfplugindocs reads the schema under registry.terraform.io/hashicorp/<name> only.
const address = "registry.terraform.io/hashicorp/meshstack"

type replacement struct {
	file     string
	old, new string
}

func replacements() []replacement {
	return []replacement{
		{
			old: "https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments",
			new: "https://opentofu.org/docs/language/ephemerality/write-only-attributes/",
		},
		{
			old: "are supported in Terraform 1.11 and later",
			new: "are supported in OpenTofu 1.11 and later",
		},
		{
			file: filepath.Join("docs", "index.md"),
			old:  "__MIN_MESHSTACK_VERSION__",
			new:  client.MinMeshStackVersion.String(),
		},
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	work, err := os.MkdirTemp("", "generate-docs-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()

	schema, err := providerSchema(work)
	if err != nil {
		return err
	}
	if err := command("go", "tool", "tfplugindocs", "generate", "--providers-schema", schema).Run(); err != nil {
		return fmt.Errorf("tfplugindocs: %w", err)
	}
	return rewriteDocs("docs", replacements())
}

func providerSchema(work string) (string, error) {
	if err := command("go", "build", "-o", filepath.Join(work, "terraform-provider-meshstack"), ".").Run(); err != nil {
		return "", fmt.Errorf("go build: %w", err)
	}
	mainTF := fmt.Sprintf("terraform {\n  required_providers {\n    meshstack = { source = %q }\n  }\n}\n", address)
	if err := os.WriteFile(filepath.Join(work, "main.tf"), []byte(mainTF), 0o644); err != nil {
		return "", err
	}
	tofurc := filepath.Join(work, "tofurc")
	cliConfig := fmt.Sprintf("provider_installation {\n  dev_overrides {\n    %q = %q\n  }\n}\n", address, work)
	if err := os.WriteFile(tofurc, []byte(cliConfig), 0o644); err != nil {
		return "", err
	}

	tofu := exec.Command("tofu", "-chdir="+work, "providers", "schema", "-json") // NOSONAR a local docs tool runs tofu from the developer's PATH
	tofu.Env = append(os.Environ(), "TF_CLI_CONFIG_FILE="+tofurc)
	tofu.Stderr = os.Stderr
	out, err := tofu.Output()
	if err != nil {
		return "", fmt.Errorf("tofu providers schema: %w", err)
	}
	schema := filepath.Join(work, "schema.json")
	return schema, os.WriteFile(schema, out, 0o644)
}

func command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd
}

func rewriteDocs(dir string, replacements []replacement) error {
	found := make([]bool, len(replacements))
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		updated := string(content)
		for i, r := range replacements {
			if (r.file == "" || r.file == path) && strings.Contains(updated, r.old) {
				found[i] = true
				updated = strings.ReplaceAll(updated, r.old, r.new)
			}
		}
		if updated == string(content) {
			return nil
		}
		return os.WriteFile(path, []byte(updated), 0o644)
	})
	if err != nil {
		return err
	}
	for i, r := range replacements {
		if !found[i] {
			return fmt.Errorf("no file in %s contains %q; check the tfplugindocs output and update the replacement", cmp.Or(r.file, dir), r.old)
		}
	}
	return nil
}
