[![Build Status](https://travis-ci.org/shazow/ssh-chat.svg?branch=master)](https://travis-ci.org/shazow/ssh-chat)
[![GoDoc](https://godoc.org/github.com/shazow/ssh-chat?status.svg)](https://godoc.org/github.com/shazow/ssh-chat)
[![Downloads](https://img.shields.io/github/downloads/shazow/ssh-chat/total.svg?color=orange)](https://github.com/shazow/ssh-chat/releases)
[![Bountysource](https://www.bountysource.com/badge/team?team_id=52292&style=bounties_received)](https://www.bountysource.com/teams/ssh-chat/issues?utm_source=ssh-chat&utm_medium=shield&utm_campaign=bounties_received)


# ssh-chat

Custom SSH server written in Go. Instead of a shell, you get a chat prompt.

## This fork

[Dolfost/ssh-chat](https://github.com/Dolfost/ssh-chat) adds three things to
[shazow/ssh-chat](https://github.com/shazow/ssh-chat), for a chat that lives
in a small terminal window and should look like one:

- **Images**, never drawn into the chat. An image is a line of text,
  `[img #3 png 512x512 48K]`; the picture is kept in the server's memory (not
  on disk, not in the log) and shown only when asked for.
- **Replies**: pick a message with the keyboard, type, and the line is sent
  as an answer to it.
- **Copying** a message to the clipboard from the keyboard, for terminals
  where there is nothing to select text with.

### Keys

| Key | What it does |
|---|---|
| `Ctrl+R`, `Ctrl+T` | Pick a message, older or newer. The prompt shows it: `[you re them: what they said…]`. Type and press Enter to reply to it. |
| `Ctrl+C` | Drop the pick. |
| `Ctrl+Y` | Copy the picked message, or the last one, to your clipboard. The server asks your terminal to do it (OSC 52). |
| `Ctrl+O` | Show the picked image, or the last one. Arrows (or `h` `j` `k` `l`) browse the others, any other key hides it. |

`/keys` prints this in the chat, `/view [ID]` shows an image by its number.

A reply takes two lines, the first one saying what it answers and the answer
indented under it, so that the next message does not read as more of it:

```
┌ ruslana: are you coming to lunch
└ vlad: in ten minutes
vlad: save me a seat
```

In the log (`--log`) it is one line, `vlad: in ten minutes [re ruslana: are
you coming to lunch]`. A reply to you rings the bell like a mention does.

### Timestamps by default

`--timestamp time` (or `datetime`) starts everyone with the time in front of
each message, and `--timezone Europe/Kyiv` says whose clock that is, summer
time included; without it the time is UTC. `/timestamp` still turns it off
or sets another offset for oneself. The log stays in UTC.

### Images

The image is shown on the terminal's alternate screen, so the chat is back
untouched when it goes and nothing of the picture stays in the scrollback.
It also goes away when the window loses the keyboard focus. While it is up,
its number is in the top right corner and a line at the bottom says who sent
it and what it is.

How it is drawn depends on the terminal: iTerm2's inline images (WezTerm,
iTerm2, VS Code, Konsole, mintty) or the kitty graphics protocol (kitty,
Ghostty; an animation shows its first frame). A WebP is converted to a PNG
on the way, an animated one to its first frame: WezTerm does not decode
them. GIFs stay animated. The server guesses the protocol from `TERM`;
`/images iterm|kitty|off|auto` or `SSHCHAT_IMAGES` in the environment
(`ssh -o SetEnv=SSHCHAT_IMAGES=kitty`) say otherwise. Sixel is not supported.

A terminal carries text, so an image is sent over a second connection that
runs a command instead of joining:

```console
$ ssh -p 2022 you@host img < cat.png             # send to the room
$ ssh -p 2022 you@host img look at him < cat.png # with a caption
$ ssh -p 2022 you@host img -n cat.png < cat.png  # with its file name
$ ssh -p 2022 you@host get 3 > cat.png           # fetch image #3 back
```

The key tells the server who you are: the image is posted as the member who
is in the room with the same key, so join first, and with a key. A file name
given with `-n` (`%20` for a space) is shown in place of the format:
`[img #3 cat.png 512x512 48K]`. PNG, JPEG,
GIF and WebP are taken, up to `--image-max-bytes` (32 MiB; 0 turns images
off). The server keeps `--image-keep-bytes` of them (256 MiB) and drops the
oldest first.

### Pasting with Ctrl+V

[contrib/ssh-chat-paste](contrib/ssh-chat-paste) sends the clipboard's image
that way. It takes ssh's arguments, and its exit status says whether there
was an image at all, so a terminal can bind Ctrl+V to "send the image, or
else paste the text". For WezTerm:

```lua
local wezterm = require 'wezterm'

local paste = wezterm.action_callback(function(window, pane)
  local ok, sent = pcall(wezterm.run_child_process,
    { 'ssh-chat-paste', '-p', '2022', 'you@host' })
  if not (ok and sent) then
    window:perform_action(wezterm.action.PasteFrom 'Clipboard', pane)
  end
end)

config.keys = { { key = 'v', mods = 'CTRL', action = paste } }
```

It reads image data as it is (GIF first, so animations stay animated), and
copied files (`text/uri-list`, what file managers and sticker pickers offer)
if they are images, under their file names. A copied video becomes a GIF,
with ffmpeg.

### Nix

```nix
inputs.ssh-chat.url = "github:Dolfost/ssh-chat";
# packages.<system>.ssh-chat        the server
# packages.<system>.ssh-chat-paste  the paste helper, with its dependencies
# overlays.default                  both, replacing nixpkgs' ssh-chat
```

## Demo

Join the party:

``` console
$ ssh ssh.chat
```

Please abide by our [project's Code of Conduct](https://github.com/shazow/ssh-chat/blob/master/CODE_OF_CONDUCT.md) while participating in chat.

The host's public key is `ssh.chat ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKPrQofxXqoz2y9A7NFkkENt6iW8/mvpfes3RY/41Oyt` and the fingerprint is `SHA256:yoqMXkCysMTBsvhu2yRoMUl+EmZKlvkN+ZKmL3115xU` (as of 2021-10-13).

If you see something different, you might be [MITM](https://en.wikipedia.org/wiki/Man-in-the-middle_attack)'d.

(Apologies if the server is down, try again shortly.)


## Downloading a release

Recent releases include builds for MacOS (darwin/amd64) and Linux (386,
amd64, and ARM6 for your RaspberryPi).

**[Grab the latest binary release here](https://github.com/shazow/ssh-chat/releases/)**.

Play around with it. Additional [deploy examples are here](https://github.com/shazow/ssh-chat/wiki/Deployment).


## Compiling / Developing

Most people just want the [latest binary release](https://github.com/shazow/ssh-chat/releases/). If you're sure you want to compile it from source, read on:

You can compile ssh-chat by using `make build`. The resulting binary is portable and
can be run on any system with a similar OS and CPU arch. Go 1.8 or higher is required to compile.

If you're developing on this repo, there is a handy Makefile that should set
things up with `make run`.

Additionally, `make debug` runs the server with an http `pprof` server. This allows you to open
[http://localhost:6060/debug/pprof/]() and view profiling data. See
[net/http/pprof](http://golang.org/pkg/net/http/pprof/) for more information about `pprof`.


## Quick Start

``` console
Usage:
  ssh-chat [OPTIONS]

Application Options:
  -v, --verbose    Show verbose logging.
      --version    Print version and exit.
  -i, --identity=  Private key to identify server with. (default: ~/.ssh/id_rsa)
      --bind=      Host and port to listen on. (default: 0.0.0.0:2022)
      --admin=     File of public keys who are admins.
      --allowlist= Optional file of public keys who are allowed to connect.
      --require-pubkey
                   Refuse connections that do not present a public key. Any key is accepted.
      --motd=      Optional Message of the Day file.
      --log=       Write chat log to this file.
      --pprof=     Enable pprof http server for profiling.

Help Options:
  -h, --help       Show this help message
```

After doing `go get github.com/shazow/ssh-chat/...` on this repo, you should be able
to run a command like:

``` console
$ ssh-chat --verbose --bind ":22" --identity ~/.ssh/id_dsa
```

To bind on port 22, you'll need to make sure it's free (move any other ssh
daemons to another port) and run ssh-chat as root (or with sudo).

## Frequently Asked Questions

The FAQs can be found on the project's [Wiki page](https://github.com/shazow/ssh-chat/wiki/FAQ).
Feel free to submit more questions to be answered and added to the page.

## License

MIT
