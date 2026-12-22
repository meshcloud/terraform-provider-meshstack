{
  description = "meshStack Terraform Provider";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
  };

  outputs = { self, nixpkgs }:
    let
      supportedSystems = [ "x86_64-linux" "aarch64-darwin" ];
      forEachSupportedSystem = f: nixpkgs.lib.genAttrs supportedSystems (system: f rec {
        pkgs = import nixpkgs { inherit system; };
        # go1.27.5 fixes GO-2026-7038, -7049, -7051 and -7052. Drop this once nixos-26.11 has it (NixOS/nixpkgs#599655).
        go = pkgs.go_1_27.overrideAttrs {
          version = "1.27.5";
          src = pkgs.fetchurl {
            url = "https://go.dev/dl/go1.27.5.src.tar.gz";
            hash = "sha256-cri6xmlmaxpycG8HA7q/iTbzFhg6/UzcR5rbKlmzR3k=";
          };
        };
      });
    in
    {
      devShells = forEachSupportedSystem ({ pkgs, go }: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            # go 1.27 (pinned, in lock-step with go.mod and with meshstack-cli)
            go

            # No golangci-lint here: it is a tool directive in go.mod, built by `task lint`.

            opentofu

            # https://taskfile.dev
            go-task

            goreleaser
            zizmor
          ];

          shellHook = ''
            # Explicitly set GOROOT to Nix-installed Go
            export GOROOT="${go}/share/go"
            
            # With auto, a newer go line in go.mod would download and run another Go than this one.
            export GOTOOLCHAIN=local

            # Taskfile.yml sets the same two for its test tasks; these cover a bare `go test`.
            export TF_ACC_TERRAFORM_PATH="${pkgs.opentofu}/bin/tofu"
            export TF_ACC_PROVIDER_HOST=registry.opentofu.org
          '';
        };
      });
    };
}
