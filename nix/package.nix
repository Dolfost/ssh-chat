{ lib, buildGoModule, rev ? "dirty" }:

buildGoModule {
	pname = "ssh-chat";
	version = "1.10.1-unstable-${rev}";

	src = lib.fileset.toSource {
		root = ../.;
		fileset = lib.fileset.unions [
			../go.mod
			../go.sum
			(lib.fileset.fileFilter (f: f.hasExt "go") ../.)
		];
	};

	vendorHash = "sha256-kuW8BW8EGnxi4moXFGR+giqkvnuiw9zfiy1a2lxknrg=";

	subPackages = [ "cmd/ssh-chat" ];

	env.CGO_ENABLED = 0;
	ldflags = [ "-s" "-w" "-X main.Version=${rev}" ];

	# subPackages limits the tests too, and the tests are everywhere else.
	checkPhase = ''
		runHook preCheck
		go test ./...
		runHook postCheck
	'';

	meta = {
		description = "Chat over SSH, with images shown on request, replies and clipboard copy";
		homepage = "https://github.com/Dolfost/ssh-chat";
		license = lib.licenses.mit;
		mainProgram = "ssh-chat";
		platforms = lib.platforms.unix;
	};
}
