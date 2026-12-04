{
	description = "ssh-chat with images, replies and clipboard copy (fork of shazow/ssh-chat)";

	inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

	outputs = { self, nixpkgs }:
	let
		systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
		forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});

		# What `ssh-chat --version` and /version say: the commit it was built
		# from.
		rev = self.shortRev or self.dirtyShortRev or "dirty";

		packagesFor = pkgs: {
			ssh-chat = pkgs.callPackage ./nix/package.nix { inherit rev; };
			ssh-chat-paste = pkgs.callPackage ./nix/paste.nix { };
		};
	in {
		# ssh-chat: the server. ssh-chat-paste: the client helper that sends
		# the clipboard's image, for a Ctrl+V binding (contrib/ssh-chat-paste).
		packages = forAllSystems (pkgs:
			let p = packagesFor pkgs; in p // { default = p.ssh-chat; });

		# Replaces nixpkgs' ssh-chat, so a service written against
		# pkgs.ssh-chat picks the fork up unchanged.
		overlays.default = final: _prev: packagesFor final;

		devShells = forAllSystems (pkgs: {
			default = pkgs.mkShell {
				packages = with pkgs; [ go gopls shellcheck ];
			};
		});
	};
}
