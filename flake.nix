{
  description = "Edda HCL-to-TLA+ translator and distroless OCI image";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f system);
    in
    {
      packages = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          lib = pkgs.lib;

          # Read the pinned tla2tools.jar metadata from scripts/tla2tools.txt
          pinLines = builtins.filter
            (l: l != "" && !(lib.hasPrefix "#" l))
            (lib.splitString "\n" (builtins.readFile ./scripts/tla2tools.txt));

          parsePin = key:
            let
              prefix = "${key}=";
              line = lib.findFirst
                (lib.hasPrefix prefix)
                (throw "missing ${key} in scripts/tla2tools.txt")
                pinLines;
            in
            lib.removePrefix prefix (lib.removeSuffix "\r" line);

          tla2toolsJar = pkgs.fetchurl {
            url = parsePin "URL";
            sha256 = parsePin "SHA256";
          };

          tla2toolsShare = pkgs.runCommand "edda-tla2tools" { } ''
            mkdir -p "$out/share/edda"
            cp ${tla2toolsJar} "$out/share/edda/tla2tools.jar"
          '';

          version =
            if self ? shortRev then "git-${self.shortRev}"
            else "dev";

          edda = pkgs.buildGoModule {
            pname = "edda";
            inherit version;
            src = ./.;
            subPackages = [ "cmd/edda" ];
            vendorHash = "sha256-5qQEaXqG7SUJCNf9WZZZHFCA6deWp4L2xXn75/pnT4c=";
            env.CGO_ENABLED = 0;
            ldflags = [
              "-s"
              "-w"
              "-X main.version=${version}"
            ];
            # TLC integration tests require Java and tla2tools.jar; unit tests run without TLC.
            doCheck = true;
          };

          image = pkgs.dockerTools.buildLayeredImage {
            name = "ghcr.io/alexanderslokov/naughtian-edda";
            tag = version;

            contents = [
              edda
              pkgs.temurin-jre-bin-21
              tla2toolsShare
            ];

            extraCommands = ''
              mkdir -m 1777 tmp
              mkdir -m 0755 work
            '';

            config = {
              Entrypoint = [ "/bin/edda" ];
              WorkingDir = "/work";
              User = "65532:65532";
              Env = [
                "EDDA_TLA2TOOLS=/share/edda/tla2tools.jar"
                "PATH=/bin"
                "TMPDIR=/tmp"
              ];
              Labels = {
                "org.opencontainers.image.source" = "https://github.com/AlexanderSlokov/naughtian-edda";
                "org.opencontainers.image.title" = "edda";
                "org.opencontainers.image.version" = version;
              };
            };
          };
        in
        {
          default = edda;
          inherit edda image;
        }
      );
    };
}
