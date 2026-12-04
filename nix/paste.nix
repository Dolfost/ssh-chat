# contrib/ssh-chat-paste with what it calls. Everything is appended to PATH,
# not prepended: the user's own ssh (and its configuration) wins.
{ lib, stdenvNoCC, makeWrapper, bash, coreutils, gnugrep, gnused, file, openssh
, ffmpeg-headless, wl-clipboard, xclip, libnotify }:

stdenvNoCC.mkDerivation {
	pname = "ssh-chat-paste";
	version = "1";

	src = ../contrib/ssh-chat-paste;
	dontUnpack = true;

	nativeBuildInputs = [ makeWrapper ];
	buildInputs = [ bash ];

	installPhase = ''
		runHook preInstall
		install -Dm755 $src $out/bin/ssh-chat-paste
		patchShebangs $out/bin
		wrapProgram $out/bin/ssh-chat-paste --suffix PATH : ${lib.makeBinPath (
			[ coreutils gnugrep gnused file openssh ffmpeg-headless ]
			++ lib.optionals stdenvNoCC.hostPlatform.isLinux [ wl-clipboard xclip libnotify ]
		)}
		runHook postInstall
	'';

	meta = {
		description = "Send the clipboard's image to an ssh-chat room";
		homepage = "https://github.com/Dolfost/ssh-chat";
		license = lib.licenses.mit;
		mainProgram = "ssh-chat-paste";
		platforms = lib.platforms.unix;
	};
}
